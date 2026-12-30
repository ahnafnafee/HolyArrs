package importer

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

var (
	reDigits = regexp.MustCompile(`\d+`)
	// The next number of a list ("E02", "-E02", "-1x02", "x02", "-02"), with
	// what marks it as an episode. The second letter in [xх] is Cyrillic.
	reListedNext = regexp.MustCompile(`(?i)^(?:v\d)?[ab]?[\s._]*[-~+&]?[\s._]*((?:S\d{1,4}[\s._-]*)?Ep?\.?|\d{1,4}[xх]|[xх])?(\d{1,4})`)
)

// ListsEpisodes says whether name, read as p, clearly lists every episode of
// p. In "S01E01-4.Days" the 4 belongs to the episode's name, yet it reads as
// a range: a further number counts only when it is marked as an episode (E02,
// 1x02) or is the very next one in the same width (01-02). An air date lists
// none: it finds every episode of that day, and the file may hold one of them.
func ListsEpisodes(name string, p releasename.Result) bool {
	if p.Show == nil {
		return false
	}
	nums := p.Show.Episodes
	if len(nums) < 2 {
		nums = p.Show.Absolute
	}
	if len(nums) < 2 {
		return false
	}
	for _, at := range reDigits.FindAllStringIndex(name, -1) {
		have, rest := name[at[0]:at[1]], name[at[1]:]
		if n, _ := strconv.Atoi(have); n != nums[0] {
			continue
		}
		for {
			m := reListedNext.FindStringSubmatch(rest)
			if m == nil {
				break
			}
			was, _ := strconv.Atoi(have)
			n, _ := strconv.Atoi(m[2])
			if m[1] == "" && (n != was+1 || len(m[2]) != len(have)) {
				break
			}
			if n == nums[len(nums)-1] {
				return true
			}
			have, rest = m[2], rest[len(m[0]):]
		}
	}
	return false
}

// movingAlong keeps the spare Slots that hold a copy the step replaces. They
// take the new file with the episode picked for, so the old copy, which can
// have the very name the new one gets, does not stay behind for them.
func movingAlong(spares []int64, verSlots []mediafiles.Slot, slots map[int64]*showSlot, olds []mediafiles.File) []int64 {
	var out []int64
	for _, sl := range verSlots {
		if slots[sl.ID] == nil && slices.Contains(spares, sl.ID) && holdsOne(sl, olds) {
			out = append(out, sl.ID)
		}
	}
	return out
}

func holdsOne(sl mediafiles.Slot, fs []mediafiles.File) bool {
	return sl.FileID != nil && slices.ContainsFunc(fs, func(f mediafiles.File) bool { return f.ID == *sl.FileID })
}

// claimName settles what the step's file does to the copies in its way. It
// returns the spare Slots that move along with the step, and refuses the step
// when the name it gets in the Library is the one of a copy that another
// episode keeps.
func (t ShowTarget) claimName(ctx context.Context, q database.Lister, st *mediafiles.PlanStep, versionID int64, olds []mediafiles.File, verSlots []mediafiles.Slot, slots map[int64]*showSlot, items []mediafiles.Item) ([]int64, error) {
	if t.spares == nil {
		return nil, nil // music: a track fills one Slot
	}
	moving := movingAlong(t.spares[st.SourceFile], verSlots, slots, olds)
	at, err := t.copyAt(ctx, q, st.TargetPath, versionID)
	if err != nil || at == nil {
		return moving, err
	}
	keep := at.SlotIDs
	if slices.ContainsFunc(olds, func(f mediafiles.File) bool { return f.ID == at.ID }) {
		keep = slices.DeleteFunc(keep, func(id int64) bool { return slices.Contains(st.TargetSlotIDs, id) || slices.Contains(moving, id) })
	}
	if len(keep) == 0 {
		return moving, nil
	}
	var of []string
	for _, sl := range verSlots {
		if i := slices.IndexFunc(items, func(it mediafiles.Item) bool { return it.ID == sl.ItemID }); i >= 0 && slices.Contains(keep, sl.ID) {
			of = append(of, refLabel(items[i]))
		}
	}
	if len(of) == 0 {
		of = []string{"another episode"}
	}
	st.Method, st.TargetPath = "refuse", ""
	st.Why = append(st.Why, "a file with the same name is already in the folder as the copy of "+strings.Join(of, ", ")+"; choose another release")
	return nil, nil
}

// copyAt is the copy an episode of the Version holds at a Library path, or
// nil. Other rows there are notes that give way (TakeNotesAtTx).
func (t ShowTarget) copyAt(ctx context.Context, q database.Lister, path string, versionID int64) (*mediafiles.File, error) {
	rel, err := filepath.Rel(t.LibraryPath, path)
	if err != nil {
		return nil, err
	}
	fs, err := database.Select[mediafiles.File](ctx, q, "files",
		"version_id = ? AND relative_path = ? AND state = 'present' AND origin != 'found' AND slot_ids != '[]'", versionID, filepath.ToSlash(rel))
	if err != nil || len(fs) == 0 {
		return nil, err
	}
	return &fs[0], nil
}

// sparesTx keeps the spare Slots that may take the file the step placed: one
// that still holds a copy the file replaced, and one with no copy that was not
// removed and that no search, release or other download is about to fill. They
// are read here, since each can have changed while the file was copied. When
// another episode took the file's name meanwhile, nothing is recorded, and the
// next try refuses the file.
func (t ShowTarget) sparesTx(ctx context.Context, tx *sql.Tx, st mediafiles.PlanStep, versionID int64, slots map[int64]*showSlot, moving []int64, olds []mediafiles.File) ([]int64, error) {
	if t.spares == nil {
		return nil, nil
	}
	if at, err := t.copyAt(ctx, tx, st.TargetPath, versionID); err != nil {
		return nil, err
	} else if at != nil {
		return nil, errors.New("another episode's copy took the name " + at.RelativePath + " while this file was placed")
	}
	var out []int64
	for _, id := range t.spares[st.SourceFile] {
		if slots[id] != nil {
			continue
		}
		var sl mediafiles.Slot
		if err := database.Get(ctx, tx, "slots", id, &sl); err != nil {
			return nil, err
		}
		if sl.FileID != nil {
			if slices.Contains(moving, id) && holdsOne(sl, olds) {
				out = append(out, id)
			}
			continue
		}
		switch sl.State {
		case mediafiles.SlotRemoved, mediafiles.SlotSearching, mediafiles.SlotHeld, mediafiles.SlotChosen,
			mediafiles.SlotDownloading, mediafiles.SlotStalled, mediafiles.SlotImporting:
			continue
		}
		// A Slot can wait for a decision while its own download still runs.
		if sl.ActiveDownloadID != nil {
			var d domain.Download
			if err := database.Get(ctx, tx, "downloads", *sl.ActiveDownloadID, &d); err != nil && !errors.Is(err, database.ErrNotFound) {
				return nil, err
			}
			if slices.Contains([]string{"sent", "queued", "downloading", "stalled", "paused"}, d.State) {
				continue
			}
		}
		out = append(out, id)
	}
	return out, nil
}

// shareTx puts the file just placed on the spare Slots too, and adds them to
// the import's Slots so that it tells of them. A Slot whose old copy was
// replaced while a better one is on its way keeps waiting for that one.
func shareTx(ctx context.Context, tx *sql.Tx, ids []int64, items []mediafiles.Item, slots map[int64]*showSlot, fileID int64, goodEnough bool, r mediafiles.PlaceResult, olds []mediafiles.File, kept func(*showSlot) bool) error {
	for _, id := range ids {
		ss := &showSlot{live: true, step: -1, outcome: "placed"}
		if err := database.Get(ctx, tx, "slots", id, &ss.sl); err != nil {
			return err
		}
		if i := slices.IndexFunc(items, func(it mediafiles.Item) bool { return it.ID == ss.sl.ItemID }); i >= 0 {
			ss.it = items[i]
		}
		slots[id] = ss
		if ss.sl.FileID != nil && ss.sl.State != mediafiles.SlotInLibrary && ss.sl.State != mediafiles.SlotBetterWanted {
			ss.to = ss.sl.State
			if ss.sl.LastReason != nil {
				ss.reason = *ss.sl.LastReason
			}
			if err := swapFileTx(tx, id, fileID, goodEnough); err != nil {
				return err
			}
			continue
		}
		ss.to, ss.reason = mediafiles.SlotInLibrary, placedHow(r, nil)
		if ss.sl.FileID != nil {
			ss.reason = placedHow(r, olds)
		}
		why := ss.reason
		if !goodEnough && kept(ss) {
			ss.to = mediafiles.SlotBetterWanted
			why += belowGoodEnoughWhy
		}
		if err := mediafiles.ShareFileTx(tx, id, mediafiles.Slot{FileID: &fileID, GoodEnough: goodEnough, State: ss.to, LastReason: &why}); err != nil {
			return err
		}
	}
	return nil
}
