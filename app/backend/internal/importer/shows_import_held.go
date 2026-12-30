package importer

import (
	"context"
	"database/sql"
	"log"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// covers says whether one step, which fills these Slots, holds every episode
// of an old copy. Only then may that copy leave its spot before the step runs:
// a copy that also holds an episode of another step would be gone if that
// other step then fails.
func covers(filled []int64, f mediafiles.File) bool {
	for _, id := range f.SlotIDs {
		if !slices.Contains(filled, id) {
			return false
		}
	}
	return true
}

// placedSlots lists the episodes that really got a new copy. The plan says
// which steps should fill an episode, but a step can still fail when it
// runs, and an old copy that holds two episodes is then the only copy of
// the one whose step failed.
func placedSlots(plan []mediafiles.PlanStep, moving map[int][]int64, res []mediafiles.PlaceResult) map[int64]bool {
	out := map[int64]bool{}
	for k, st := range plan {
		if k < len(res) && res[k].Outcome == "placed" {
			for _, id := range slices.Concat(st.TargetSlotIDs, moving[k]) {
				out[id] = true
			}
		}
	}
	return out
}

// allIn says whether every id is in set.
func allIn(ids []int64, set map[int64]bool) bool {
	for _, id := range ids {
		if !set[id] {
			return false
		}
	}
	return true
}

// notIn lists the ids that are not in set, in order.
func notIn(ids []int64, set map[int64]bool) []int64 {
	var out []int64
	for _, id := range ids {
		if !set[id] {
			out = append(out, id)
		}
	}
	return out
}

// slotFiles lists the present files the download's slots held when this
// run began, each once. A file stays a candidate to bring back even when
// this run refused or dropped the step that would have replaced it.
func slotFiles(ctx context.Context, db *sql.DB, slots map[int64]*showSlot) []mediafiles.File {
	seen := map[int64]bool{}
	var out []mediafiles.File
	for _, ss := range slots {
		if ss == nil || ss.sl.FileID == nil || seen[*ss.sl.FileID] {
			continue
		}
		seen[*ss.sl.FileID] = true
		var f mediafiles.File
		if err := database.Get(ctx, db, "files", *ss.sl.FileID, &f); err == nil && f.State == "present" {
			out = append(out, f)
		}
	}
	return out
}

// keepOldCopies brings back every old copy that keeps an episode or a track,
// when an earlier run that was cut short had set it aside: whether or not this
// run's plan holds all of its episodes, whether or not its step was refused,
// and whether or not any step placed. Copies set aside in this run are already
// back by now. It returns stuck, the ones this run could not put back, with
// those that cannot come back now, their place taken or the move failed
// (putBackHeld, as for movies). Their Slots hold no file from here on. A file
// the Library has only since the import started is not one it set aside.
func keepOldCopies(fs []mediafiles.File, started time.Time, stuck []stuckHold, slots map[int64]*showSlot, recorded []string, replaced func(mediafiles.File) bool,
	abs func(mediafiles.File) string) []stuckHold {
	for _, f := range fs {
		if replaced(f) || f.CreatedAt.After(started) || slices.ContainsFunc(stuck, func(h stuckHold) bool { return h.fileID == f.ID }) {
			continue
		}
		if held, err := putBackHeld(heldFrom(recorded, f.RelativePath), abs(f), f); err != nil {
			log.Printf("importer: putting the old copy back from %s: %v", held, err)
			stuck = append(stuck, stuckHold{f.ID, f.RelativePath, held, err})
		}
	}
	for _, h := range stuck {
		for _, ss := range slots {
			if ss.sl.FileID != nil && *ss.sl.FileID == h.fileID {
				ss.sl.FileID = nil
			}
		}
	}
	return stuck
}

// writeWithStuck is an import's own write with its stuck old copies recorded in
// it, as for movies: both are saved or neither is, so a try that is cut off or
// cannot save finds everything as it was.
func (im *Importer) writeWithStuck(ctx context.Context, libPath string, titleID, slotID int64, stuck []stuckHold, by domain.Actor, write func(*sql.Tx) error) error {
	rels := make([]string, len(stuck))
	err := im.Store.Write(ctx, func(tx *sql.Tx) (err error) {
		for i, h := range stuck {
			if rels[i], err = recordStuckHoldTx(tx, libPath, h.to, h.fileID, by); err != nil {
				return err
			}
		}
		return write(tx)
	})
	if err != nil {
		return err
	}
	for i, h := range stuck {
		own, f := slotID, mediafiles.File{} // its own episode or track, not the download's first
		if database.Get(ctx, im.Store.Read(), "files", h.fileID, &f) == nil && len(f.SlotIDs) > 0 {
			own = f.SlotIDs[0]
		}
		im.stuckHoldEvents(ctx, titleID, own, h.fileID, h.from, rels[i], h.why, by)
	}
	return nil
}
