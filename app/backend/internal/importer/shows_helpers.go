package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

func anyStuck(slots map[int64]*showSlot) bool {
	for _, ss := range slots {
		if ss.live && ss.outcome == "stuck" {
			return true
		}
	}
	return false
}

func refLabel(it mediafiles.Item) string {
	if it.Kind == "track" {
		d, n := 1, 0
		if it.Numbers.Disc != nil {
			d = *it.Numbers.Disc
		}
		if it.Numbers.Track != nil {
			n = *it.Numbers.Track
		}
		return trackLabel(d, n, map[bool]int{false: 1, true: 2}[d > 1])
	}
	s, e := 0, 0
	if it.Numbers.Season != nil {
		s = *it.Numbers.Season
	}
	if it.Numbers.Episode != nil {
		e = *it.Numbers.Episode
	}
	return fmt.Sprintf("S%02dE%02d", s, e)
}

func fileName(f mediafiles.File) string {
	if f.ReleaseName != nil && *f.ReleaseName != "" {
		return *f.ReleaseName
	}
	return strings.TrimSuffix(path.Base(f.RelativePath), path.Ext(f.RelativePath))
}

func jsonIDs(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// turnDownForTx turns the Release down for these Slots, keeping why as the reason
// it shows. One already turned down whole stays so.
func turnDownForTx(tx *sql.Tx, releaseID int64, slotIDs []int64, why string, by domain.Actor) error {
	var cur sql.NullString
	var state string
	if err := tx.QueryRow("SELECT json_extract(verdict, '$.turned_down_slot_ids'), state FROM releases WHERE id = ?", releaseID).Scan(&cur, &state); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if state == "turned_down" && !cur.Valid {
		return nil
	}
	ids := []int64{}
	if cur.Valid {
		for _, s := range strings.Split(strings.Trim(cur.String, "[]"), ",") {
			if n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil && !slices.Contains(ids, n) {
				ids = append(ids, n)
			}
		}
	}
	for _, id := range slotIDs {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	_, err := tx.Exec(`UPDATE releases SET state = 'turned_down', hold_until = NULL,
		verdict = json_set(json_set(COALESCE(verdict, '{}'), '$.turned_down_slot_ids', json(?)), '$.turned_down_reason', ?), updated_at = ?, updated_by = ? WHERE id = ?`,
		jsonIDs(ids), why, database.FormatTime(time.Now()), actorText(by), releaseID)
	return err
}

// reopenPack moves a finished season pack back to downloading, so the poll
// follows its files still coming.
func reopenPack(ctx context.Context, s *database.Store, id int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE downloads SET state = 'downloading', finished_at = NULL WHERE id = ? AND state = 'finished'", id)
		return err
	})
}

// shortNameOf reports whether a file's title is the show under a short name: a
// run of words from the grabbed release's title (not its group or tags) or one
// of the show's names, which a group takes for an arc ("[Judas] Beerus -
// S01E05"), or their initials, which it takes for the whole show ("[Judas]
// DBS - S01E05"), or its words glued together ("housedragon"). It is the
// show's own short name, not another show's.
func shortNameOf(title string, t ShowTarget) bool {
	return grabShortName(title, t.ReleaseName, releasename.Hints{Show: true}, append([]string{t.Show.Name}, t.Show.Aliases...))
}

// grabShortName is shortNameOf with the Title's names and the grabbed
// release's name given apart.
func grabShortName(title, release string, h releasename.Hints, names []string) bool {
	w, names := grabWords(title, release, h, names)
	if len(w) == 0 {
		return false
	}
	for _, n := range names {
		nw := mediafiles.FoldWords(n)
		for i := 0; i+len(w) <= len(nw); i++ {
			if slices.Equal(nw[i:i+len(w)], w) {
				return true
			}
		}
		if len(w) == 1 && len(w[0]) > 1 && (initialsOf(nw, w[0]) || gluedOf(nw, w[0])) {
			return true
		}
	}
	return false
}

// initialsOf reports whether a word spells out the first letters of a run of
// name words, "dbs" for "Dragon Ball Super Beerus". A word of one letter is
// no short name.
func initialsOf(name []string, word string) bool {
	letters := []rune(word)
	if len(letters) < 2 || len(letters) > len(name) {
		return false
	}
	for i, r := range letters {
		if name[i] == "" || []rune(name[i])[0] != r {
			return false
		}
	}
	return true
}

// placedHow is a Slot's reason once its file is placed.
func placedHow(r mediafiles.PlaceResult, olds []mediafiles.File) string {
	how := "placed by " + r.PlacedBy
	if r.FellBack {
		how += " (hardlink not possible)"
	}
	if len(olds) > 0 {
		how += "; replaced " + fileName(olds[0])
	}
	return how
}

const belowGoodEnoughWhy = "; below good enough, so a better copy is sought"

// fillSlotsTx puts a placed file on the download's own Slots, and keeps
// looking for a better copy where one is wanted.
func fillSlotsTx(tx *sql.Tx, ids []int64, slots map[int64]*showSlot, fileID int64, goodEnough bool, how string, kept func(*showSlot) bool, by domain.Actor) error {
	for _, id := range ids {
		ss := slots[id]
		if _, err := tx.Exec("UPDATE slots SET file_id = ?, active_download_id = NULL, good_enough = ? WHERE id = ?", fileID, goodEnough, id); err != nil {
			return err
		}
		ss.to, ss.reason = mediafiles.SlotInLibrary, how
		if err := mediafiles.MoveSlotTx(tx, id, ss.to, ss.reason, by); err != nil {
			return err
		}
		if !goodEnough && kept(ss) {
			ss.to = mediafiles.SlotBetterWanted
			if err := mediafiles.MoveSlotTx(tx, id, ss.to, ss.reason+belowGoodEnoughWhy, by); err != nil {
				return err
			}
		}
	}
	return nil
}

// swapFileTx puts another file on a Slot and changes nothing else of it.
func swapFileTx(tx *sql.Tx, id, fileID int64, goodEnough bool) error {
	_, err := tx.Exec("UPDATE slots SET file_id = ?, good_enough = ? WHERE id = ?", fileID, goodEnough, id)
	return err
}

// markLied notes on each Slot why its file is not what the Release said.
func markLied(slots map[int64]*showSlot, ids []int64, why string) {
	for _, id := range ids {
		if ss := slots[id]; ss != nil {
			ss.lie = why
		}
	}
}

// hardlinkedSlots is the set of Slots a plan step places a file on, with
// those that move along with it.
func hardlinkedSlots(plan []mediafiles.PlanStep, moving map[int][]int64) map[int64]bool {
	filled := map[int64]bool{}
	for i, st := range plan {
		if st.Method == "hardlink" {
			for _, id := range slices.Concat(st.TargetSlotIDs, moving[i]) {
				filled[id] = true
			}
		}
	}
	return filled
}

// readShowSlots reads the Slots a download fills, with the Version and
// show they belong to; they must all be of one show and one Version.
func readShowSlots(ctx context.Context, db *sql.DB, d domain.Download) (map[int64]*showSlot, mediafiles.Version, mediafiles.Title, error) {
	slots := map[int64]*showSlot{}
	var ver mediafiles.Version
	var ti mediafiles.Title
	if len(d.SlotIDs) == 0 {
		return slots, ver, ti, nil
	}
	slotRows, err := database.Select[mediafiles.Slot](ctx, db, "slots", "id IN (SELECT value FROM json_each(?))", jsonIDs(d.SlotIDs))
	if err != nil {
		return nil, ver, ti, err
	}
	slotByID := make(map[int64]mediafiles.Slot, len(slotRows))
	itemIDs := make([]int64, 0, len(slotRows))
	for _, sl := range slotRows {
		slotByID[sl.ID] = sl
		itemIDs = append(itemIDs, sl.ItemID)
	}
	itemByID := make(map[int64]mediafiles.Item, len(itemIDs))
	if len(itemIDs) > 0 {
		itemRows, err := database.Select[mediafiles.Item](ctx, db, "items", "id IN (SELECT value FROM json_each(?))", jsonIDs(itemIDs))
		if err != nil {
			return nil, ver, ti, err
		}
		for _, it := range itemRows {
			itemByID[it.ID] = it
		}
	}
	for i, id := range d.SlotIDs {
		sl, ok := slotByID[id]
		if !ok {
			return nil, ver, ti, database.ErrNotFound
		}
		it, ok := itemByID[sl.ItemID]
		if !ok {
			return nil, ver, ti, database.ErrNotFound
		}
		ss := &showSlot{sl: sl, it: it, step: -1}
		if i == 0 {
			if err := database.Get(ctx, db, "versions", ss.sl.VersionID, &ver); err != nil {
				return nil, ver, ti, err
			}
			if err := database.Get(ctx, db, "titles", ss.it.TitleID, &ti); err != nil {
				return nil, ver, ti, err
			}
		}
		if ss.sl.VersionID != ver.ID || ss.it.TitleID != ti.ID {
			return nil, ver, ti, fmt.Errorf("download %d fills Slots of more than one show or Version", d.ID)
		}
		// A Slot another download now fills (a replacement grab) does not wait for this one.
		ss.live = (ss.sl.State == mediafiles.SlotDownloading || ss.sl.State == mediafiles.SlotImporting) &&
			(ss.sl.ActiveDownloadID == nil || *ss.sl.ActiveDownloadID == d.ID)
		slots[id] = ss
	}
	return slots, ver, ti, nil
}

// showEpisodes lists the show's episodes for the import plan; an episode
// whose Slot waits for this download (or any, in a dry run) is wanted.
func showEpisodes(items []mediafiles.Item, slotOf map[int64]int64, slots map[int64]*showSlot, dryRun bool) []Episode {
	var out []Episode
	for _, it := range items {
		e := Episode{Ref: mediafiles.EpisodeRef{ItemID: it.ID, Alias: it.Numbers.OtherNumber()}, SlotID: slotOf[it.ID]}
		e.asked = slots[e.SlotID] != nil
		if it.Numbers.Season != nil {
			e.Ref.Season = *it.Numbers.Season
		}
		if it.Numbers.Episode != nil {
			e.Ref.Episode = *it.Numbers.Episode
		}
		if it.Numbers.Absolute != nil {
			e.Ref.Absolute = *it.Numbers.Absolute
		}
		if it.Numbers.AltSeason != nil && it.Numbers.AltEpisode != nil {
			e.Ref.AltSeason, e.Ref.AltEpisode = *it.Numbers.AltSeason, *it.Numbers.AltEpisode
		}
		if it.AirDay != nil {
			e.Ref.AirDay = *it.AirDay
		}
		if it.Name != nil {
			e.Name, e.Ref.Name = *it.Name, *it.Name
		}
		if ss := slots[e.SlotID]; ss != nil && (ss.live || dryRun) {
			e.Wanted = true
		}
		out = append(out, e)
	}
	return out
}

// downReason is the reason a Release is turned down for: the first refused Slot's own reason, else what was missing, in the words of the title's kind.
func downReason(slots map[int64]*showSlot, ids []int64, music bool) string {
	for _, id := range ids {
		if ss := slots[id]; ss != nil && ss.lie != "" {
			return ss.lie
		}
	}
	if music {
		return "the files did not fill these tracks"
	}
	return "the files did not fill these episodes"
}

// placedBefore is the files earlier imports of the download placed. When that
// cannot be read it is none, which keeps a file for a person rather than not.
func placedBefore(ctx context.Context, db *sql.DB, downloadID int64) []string {
	files, err := mediafiles.PlacedSources(ctx, db, downloadID)
	if err != nil {
		slog.Warn("import: the files placed before could not be read", "download", downloadID, "error", err)
	}
	return files
}
