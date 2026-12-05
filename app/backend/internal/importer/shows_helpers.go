package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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

func turnDownForTx(tx *sql.Tx, releaseID int64, slotIDs []int64, by domain.Actor) error {
	var cur sql.NullString
	if err := tx.QueryRow("SELECT json_extract(verdict, '$.turned_down_slot_ids') FROM releases WHERE id = ?", releaseID).Scan(&cur); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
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
		jsonIDs(ids), "the files did not fill these episodes", database.FormatTime(time.Now()), actorText(by), releaseID)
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
