package sources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Resend chooses again, for a Slot waiting as wanted, the Release it had when
// its send failed on the Downloader's side. It is the same choice as before,
// not a new pick, so it skips the Pick rules, and the grab starts again. A Slot
// that is no longer wanted (a search or a person got there first) or a Release
// turned down for it is refused with ErrBusy and nothing changes. The other
// Slots of a season pack that lost the same send are chosen again with it.
func (s *Searcher) Resend(ctx context.Context, slotID, releaseID int64, by domain.Actor) error {
	var rel domain.Release
	if err := database.Get(ctx, s.Store.Read(), "releases", releaseID, &rel); err != nil {
		return ErrNoRelease
	}
	if s.autoOff(ctx) {
		return fmt.Errorf("%w: %s", ErrBusy, autoOffWhy)
	}
	if TurnedDownFor(rel, slotID) {
		return fmt.Errorf("%w: the Release was turned down", ErrBusy)
	}
	var also []int64
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		st, err := choiceStateTx(tx, slotID)
		if err != nil {
			return err
		}
		if st != mediafiles.SlotWanted {
			return busyErr(st)
		}
		if err := passOverHeldTx(tx, slotID, rel.ID, by); err != nil {
			return err
		}
		// The failed send no longer counts, so the Source may have filled up since.
		if err := grabRoomTx(ctx, tx, rel.ID); err != nil {
			return err
		}
		if err := markChosenTx(tx, rel.ID, slotID, by); err != nil {
			return err
		}
		if err := moveSlotTx(tx, slotID, mediafiles.SlotChosen, "sent again: "+rel.Name, by, rel.ID); err != nil {
			return err
		}
		// A season pack is one send for many Slots, and every one of them lost it.
		// The others still wanted after that lost send are chosen again with it, so
		// the one grab takes them all instead of each sending the pack once more.
		for _, id := range PickSlots(rel) {
			if id == slotID || TurnedDownFor(rel, id) || !mediafiles.SlotNotSent(ctx, tx, id) {
				continue
			}
			if st, err := choiceStateTx(tx, id); err != nil || st != mediafiles.SlotWanted {
				continue
			}
			if err := passOverHeldTx(tx, id, rel.ID, by); err != nil {
				return err
			}
			if err := markChosenTx(tx, rel.ID, id, by); err != nil {
				return err
			}
			if err := moveSlotTx(tx, id, mediafiles.SlotChosen, "sent again: "+rel.Name, by, rel.ID); err != nil {
				return err
			}
			also = append(also, id)
		}
		return nil
	})
	if err != nil {
		if sourceFull(err) == nil {
			return err
		}
		if err := s.holdFull(ctx, err, s.lostWith(ctx, rel, slotID), rel.ID, rel.Name, by); err != nil {
			return err
		}
		return ErrHeldForRoom
	}
	for _, id := range append([]int64{slotID}, also...) {
		s.publish("slot", map[string]any{"id": id, "state": mediafiles.SlotChosen, "reason": "sent again: " + rel.Name})
	}
	if s.OnChosen != nil {
		s.OnChosen(ctx, slotID, rel.ID)
	}
	return nil
}

// ErrHeldForRoom says a Release was not sent again but waits: its Source has no pick left.
var ErrHeldForRoom = errors.New("the Release waits for its indexer's pick limit")

// lostWith lists the Slot and the others of its season pack that lost the same send.
func (s *Searcher) lostWith(ctx context.Context, rel domain.Release, slotID int64) []int64 {
	out := []int64{slotID}
	for _, id := range PickSlots(rel) {
		if id != slotID && !TurnedDownFor(rel, id) && mediafiles.SlotNotSent(ctx, s.Store.Read(), id) {
			out = append(out, id)
		}
	}
	return out
}
