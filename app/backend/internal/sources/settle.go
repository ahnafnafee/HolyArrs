package sources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// settlePicks settles show picks, choosing or holding each release for all its
// Slots in one write. When another search took some of a pick's Slots first, it
// picks again for the rest. It returns how many were chosen and held, the Slots
// they took and the picks that took them. note is what the search or feed says
// about the Sources it used. send is told of each chosen Release (see OnChosen).
func (s *Searcher) settlePicks(ctx context.Context, by domain.Actor, jobID *int64, titleID int64, labels map[int64]string, all []found, vs []mediafiles.Verdict, ids []int64,
	picks []showPick, how, note string, send func(ctx context.Context, slotID, releaseID int64)) (int, int, map[int64]bool, []showPick) {
	chosen, held := 0, 0
	took := map[int64]bool{}
	var settled []showPick
	tried, closed := map[int]bool{}, map[int64]bool{}
	queue, lost := picks, false
	for {
		if len(queue) == 0 && lost {
			// Only Releases not tried yet come back, so this ends.
			queue, lost = s.pickAgain(ctx, all, vs, tried, closed), false
		}
		if len(queue) == 0 {
			break
		}
		pk := queue[0]
		queue = queue[1:]
		tried[pk.idx] = true
		name := all[pk.idx].item.Title
		var err error
		if pk.held {
			err = s.settleHeldFor(ctx, pk.slots, ids[pk.idx], name, vs[pk.idx], by)
		} else {
			err = s.settleChosenMany(guarded(ctx, vs[pk.idx]), pk.slots, ids[pk.idx], name, by)
		}
		// Its Source gave its last pick to another search meanwhile: it waits.
		if sourceFull(err) != nil {
			err = s.holdFull(ctx, err, pk.slots, ids[pk.idx], name, by)
			if err == nil && s.slotTaken(ctx, pk.slots) {
				lost = true // another search took one first: pick again for the rest
				continue
			}
			for _, id := range pk.slots {
				closed[id], took[id] = true, true
			}
			if err == nil && s.slotState(ctx, pk.slots[0]) == mediafiles.SlotHeld {
				held++
			}
			continue
		}
		if errors.Is(err, ErrBusy) && s.slotTaken(ctx, pk.slots) {
			lost = true
			continue
		}
		for _, id := range pk.slots {
			closed[id] = true
		}
		if err != nil {
			continue
		}
		settled = append(settled, pk)
		eps := make([]string, 0, len(pk.slots))
		for _, id := range pk.slots {
			took[id] = true
			if l := labels[id]; l != "" && !slices.Contains(eps, l) {
				eps = append(eps, l)
			}
		}
		data := noted(heldData(ids[pk.idx], vs[pk.idx]), note)
		data["slot_ids"], data["episodes"] = pk.slots, eps
		for _, id := range pk.slots {
			if pk.held {
				s.addEvent(ctx, by, jobID, titleID, id, EventReleaseHeld, fmt.Sprintf("%s holding %s for %s", how, name, strings.Join(eps, ", ")), data)
				s.publish("slot", map[string]any{"id": id, "state": mediafiles.SlotHeld, "reason": holdingWhy(name, vs[pk.idx])})
			} else {
				s.addEvent(ctx, by, jobID, titleID, id, EventReleaseChosen, fmt.Sprintf("%s chose %s for %s", how, name, strings.Join(eps, ", ")), data)
				s.publish("slot", map[string]any{"id": id, "state": mediafiles.SlotChosen, "reason": "chose " + name})
			}
		}
		if pk.held {
			held++
			continue
		}
		chosen++
		if send != nil {
			send(ctx, pk.slots[0], ids[pk.idx])
		}
	}
	return chosen, held, took, settled
}

// slotTaken reports whether one of the Slots is no longer looking.
func (s *Searcher) slotTaken(ctx context.Context, slotIDs []int64) bool {
	return slices.ContainsFunc(slotIDs, func(id int64) bool { return !slices.Contains(pickStates, s.slotState(ctx, id)) })
}

// pickAgain picks from the passing Releases not tried yet whose Slots are all
// still looking. Slots in closed are done with, and a held Slot keeps its hold.
func (s *Searcher) pickAgain(ctx context.Context, all []found, vs []mediafiles.Verdict, tried map[int]bool, closed map[int64]bool) []showPick {
	open := map[int64]bool{}
	isOpen := func(id int64) bool {
		ok, read := open[id]
		if !read {
			st := s.slotState(ctx, id)
			ok = !closed[id] && st != mediafiles.SlotHeld && slices.Contains(pickStates, st)
			open[id] = ok
		}
		return ok
	}
	left := slices.Clone(vs)
	for i := range left {
		if tried[i] || slices.ContainsFunc(left[i].SlotIDs, func(id int64) bool { return !isOpen(id) }) {
			left[i].Passed = false
		}
	}
	picks := s.pickShow(ctx, all, left, time.Now().UTC())
	for _, pk := range picks {
		vs[pk.idx] = left[pk.idx] // a wait it was given, too
	}
	return picks
}

// settleChosenMany makes a release the pick of several Slots in one write, as
// for a season pack: one release, one Download, many Slots. Every Slot is read
// again inside the write, and when one is no longer looking it returns ErrBusy
// and nothing changes.
func (s *Searcher) settleChosenMany(ctx context.Context, slotIDs []int64, releaseID int64, name string, by domain.Actor) error {
	if len(slotIDs) == 0 {
		return errors.New("no Slot to choose the Release for")
	}
	if len(slotIDs) == 1 {
		return s.settleChosen(ctx, slotIDs[0], releaseID, name, by)
	}
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := s.policyTx(ctx, tx, slotIDs); err != nil {
			return err
		}
		for _, id := range slotIDs {
			from, err := choiceStateTx(tx, id)
			if err != nil {
				return err
			}
			if !slices.Contains(pickStates, from) {
				return busyErr(from)
			}
		}
		if err := grabRoomTx(ctx, tx, releaseID); err != nil {
			return err
		}
		for _, id := range slotIDs {
			if err := moveSlotTx(tx, id, mediafiles.SlotChosen, "chose "+name, by, releaseID); err != nil {
				return err
			}
			if err := passOverHeldTx(tx, id, releaseID, by); err != nil {
				return err
			}
		}
		return pickReleaseTx(tx, releaseID, "chosen", nil, slotIDs, by)
	})
	s.settleLost(ctx, err, releaseID, slotIDs, by)
	return err
}

// settleHeldMany holds a release for several Slots until its wait is over.
func (s *Searcher) settleHeldMany(ctx context.Context, slotIDs []int64, releaseID int64, name string, until time.Time, by domain.Actor) error {
	if len(slotIDs) == 1 {
		return s.settleHeld(ctx, slotIDs[0], releaseID, name, until, by)
	}
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := s.policyTx(ctx, tx, slotIDs); err != nil {
			return err
		}
		for _, id := range slotIDs {
			from, err := choiceStateTx(tx, id)
			if err != nil {
				return err
			}
			if !slices.Contains(pickStates, from) {
				return busyErr(from)
			}
		}
		for _, id := range slotIDs {
			if err := passOverHeldTx(tx, id, releaseID, by); err != nil {
				return err
			}
			if err := moveSlotTx(tx, id, mediafiles.SlotHeld, "holding "+name, by, releaseID); err != nil {
				return err
			}
			if err := mediafiles.SetSlotHeldTx(tx, id, releaseID, until); err != nil {
				return err
			}
		}
		return pickReleaseTx(tx, releaseID, "held", &until, slotIDs, by)
	})
	s.settleLost(ctx, err, releaseID, slotIDs, by)
	return err
}

// pickReleaseTx marks a release chosen or held for its Slots. The Slots it
// fills are added to the verdict's pick_slot_ids, which the Download reads;
// Slots of another Version picked for the same release stay listed, and the
// Download keeps to one Version and the Slots still chosen for it.
func pickReleaseTx(tx *sql.Tx, releaseID int64, state string, until *time.Time, slotIDs []int64, by domain.Actor) error {
	if err := markPickedTx(tx, releaseID, state, until, slotIDs, by); err != nil {
		return err
	}
	// Whatever policy hold these Slots had on the Release is over; a policy hold sets it again after.
	return clearPolicyHoldsTx(tx, releaseID, slotIDs...)
}

// PickSlots lists the Slots a release was chosen or held for when it fills
// more than one, or nil otherwise.
func PickSlots(rel domain.Release) []int64 {
	xs, _ := rel.Verdict["pick_slot_ids"].([]any)
	if len(xs) < 2 {
		return nil
	}
	out := make([]int64, 0, len(xs))
	for _, x := range xs {
		if f, ok := x.(float64); ok {
			out = append(out, int64(f))
		}
	}
	return out
}
