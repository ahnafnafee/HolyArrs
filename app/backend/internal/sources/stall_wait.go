package sources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// holdStalled holds back a passing Release whose Downloads stalled in a row,
// for a wait that grows with each stall (mediafiles.StallWait). A dead VPN
// then does not get the same Release sent into it every day. The Release
// is never turned down for it, and a person's own search is not held.
func (s *Searcher) holdStalled(ctx context.Context, rels []mediafiles.ReleaseFacts, vs []mediafiles.Verdict, hand bool, now time.Time) {
	if hand {
		return
	}
	var names []string
	for i := range vs {
		if vs[i].Passed {
			names = append(names, rels[i].Name)
			if rels[i].InfoHash != "" {
				names = append(names, mediafiles.TorrentStallKey(rels[i].InfoHash))
			}
		}
	}
	s.holdDeadRoutes(ctx, rels, vs, now)
	stalls, err := mediafiles.StallStreaks(ctx, s.Store.Read(), names)
	if err != nil || len(stalls) == 0 {
		return
	}
	for i := range vs {
		st := stalls[rels[i].Name]
		if byHash := stalls[mediafiles.TorrentStallKey(rels[i].InfoHash)]; byHash.Until().After(st.Until()) {
			st = byHash
		}
		until := st.Until()
		if !vs[i].Passed || !now.Before(until) || vs[i].HoldUntil != nil && !vs[i].HoldUntil.Before(until) {
			continue
		}
		vs[i].Outcome, vs[i].HoldUntil = "held", &until
		vs[i].Reasons = append(vs[i].Reasons, mediafiles.Reason{Step: "wait", Rule: "stalled", Effect: "hold",
			Detail: fmt.Sprintf("held until %s: its download stalled %d times in a row", until.UTC().Format(time.RFC3339), st.Count)})
	}
}

// errKeptLooking says the Slots were left looking instead of held: their only
// winner waits out a stall hold.
var errKeptLooking = errors.New("the only passing Release is held for stalling")

// stallKeptReason is a Slot's reason while its only candidate waits out a stall hold.
func stallKeptReason(name string, until time.Time) string {
	return fmt.Sprintf("the only candidate, %s, is held for stalling until %s; still looking for another", name, until.UTC().Format(time.RFC3339))
}

// keepLooking leaves the Slots wanted (better wanted with a file) when their
// only winner waits out a stall hold. Holding the Slot would keep the missing
// search off it for the whole wait, and the same dead Release would win again
// when the wait ends. The Release keeps its own hold, so it is not sent
// before then. It returns errKeptLooking once the Slots are settled.
func (s *Searcher) keepLooking(ctx context.Context, slotIDs []int64, releaseID int64, name string, until time.Time, by domain.Actor) error {
	reason := stallKeptReason(name, until)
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
			// A Slot already held for another Release keeps that hold: it is
			// due to be sent, which the stall-held one is not.
			if held, err := mediafiles.HeldReleaseOf(ctx, tx, id); err != nil {
				return err
			} else if held.Valid && held.Int64 != releaseID {
				continue
			}
			if err := passOverHeldTx(tx, id, releaseID, by); err != nil {
				return err
			}
			to := mediafiles.SlotWanted
			if has, err := mediafiles.SlotHasFileTx(tx, id); err != nil {
				return err
			} else if has {
				to = mediafiles.SlotBetterWanted
			}
			if err := moveSlotTx(tx, id, to, reason, by, releaseID); err != nil {
				return err
			}
		}
		return nil
	})
	s.settleLost(ctx, err, releaseID, slotIDs, by)
	if err != nil {
		return err
	}
	return errKeptLooking
}

// reportKeptLooking records a search whose only winner waits out a stall hold:
// the Slots stay looking, so the search ends without a pick. The last search's
// results never stop at such a winner either (Handle): a full search may find
// another Release.
func (s *Searcher) reportKeptLooking(ctx context.Context, r *jobs.Run, result map[string]any, by domain.Actor, titleID, slotID, releaseID int64, name string, until time.Time, note string) {
	reason := stallKeptReason(name, until)
	result["kept_looking"] = releaseID
	jobID := r.Job.ID
	s.addEvent(ctx, by, &jobID, titleID, slotID, EventSearchDone, reason, noted(map[string]any{"release_id": releaseID}, note))
	s.publish("slot", map[string]any{"id": slotID, "state": s.slotState(ctx, slotID), "reason": reason})
	r.SetResult(result)
}

// heldUnsettled finishes a search whose held winner did not hold its Slots:
// they were left looking (errKeptLooking) or became busy (ErrBusy). It
// reports false for any other result.
func (s *Searcher) heldUnsettled(ctx context.Context, r *jobs.Run, result map[string]any, err error, by domain.Actor, titleID, slotID, releaseID int64, name string, until *time.Time, note string) bool {
	switch {
	case errors.Is(err, errKeptLooking) && until != nil:
		s.reportKeptLooking(ctx, r, result, by, titleID, slotID, releaseID, name, *until, note)
	case errors.Is(err, ErrBusy):
		result["skipped"] = err.Error()
		r.SetResult(result)
	default:
		return false
	}
	return true
}

// stallOnlyHold is a Slot held for a Release only by its stall hold, and when
// that hold ends.
type stallOnlyHold struct {
	slotID, releaseID int64
	name              string
	until             time.Time
}

// stallOnlyHolds lists the Slots that hold a Release only for its stall hold,
// as an older build left them. A Slot whose wait ends later than the stall
// hold is held for something else and is not listed.
func (s *Searcher) stallOnlyHolds(ctx context.Context, now time.Time) ([]stallOnlyHold, error) {
	slots, err := mediafiles.HeldSlotsWaiting(ctx, s.Store.Read(), now)
	if err != nil || len(slots) == 0 {
		return nil, err
	}
	ids := make([]int64, 0, len(slots))
	for _, sl := range slots {
		ids = append(ids, *sl.HeldReleaseID)
	}
	// One read for every held Release's name: this runs each minute.
	byID, err := releaseNames(ctx, s.Store.Read(), ids)
	if err != nil || len(byID) == 0 {
		return nil, err
	}
	stalls, err := mediafiles.StallStreaks(ctx, s.Store.Read(), slices.Collect(maps.Values(byID)))
	if err != nil || len(stalls) == 0 {
		return nil, err
	}
	var out []stallOnlyHold
	for _, sl := range slots {
		name, ok := byID[*sl.HeldReleaseID]
		st, stalled := stalls[name]
		until := st.Until()
		// The stored wait may have lost a little precision, hence the minute.
		if !ok || !stalled || !now.Before(until) || until.Add(time.Minute).Before(*sl.NextTryAt) {
			continue
		}
		out = append(out, stallOnlyHold{slotID: sl.ID, releaseID: *sl.HeldReleaseID, name: name, until: until})
	}
	return out, nil
}

// freeStallHeld sends the Slots stallOnlyHolds lists back to looking; such a
// Slot would otherwise sit out the whole wait unsearched.
func (s *Searcher) freeStallHeld(ctx context.Context, by domain.Actor, now time.Time) error {
	holds, err := s.stallOnlyHolds(ctx, now)
	if err != nil {
		return err
	}
	for _, h := range holds {
		if err := s.Store.Write(ctx, func(tx *sql.Tx) error {
			return unholdTx(tx, h.releaseID, stallKeptReason(h.name, h.until), by, h.slotID)
		}); err != nil {
			return err
		}
	}
	return nil
}

// holdDeadRoutes holds every passing Release whose protocol has no Downloader
// that is moving: two Releases stalled on each one within the last day and none
// has moved since (a dead VPN). Sending the next Release there would stall
// the same way, so it waits with the stalled one. Not turned down.
func (s *Searcher) holdDeadRoutes(ctx context.Context, rels []mediafiles.ReleaseFacts, vs []mediafiles.Verdict, now time.Time) {
	if s.DeadRoutes == nil {
		return
	}
	dead, err := s.DeadRoutes(ctx, now)
	if err != nil || len(dead) == 0 {
		return
	}
	for i := range vs {
		until, ok := dead[rels[i].Protocol]
		if !ok || !vs[i].Passed || vs[i].HoldUntil != nil && !vs[i].HoldUntil.Before(until) {
			continue
		}
		vs[i].Outcome, vs[i].HoldUntil = "held", &until
		vs[i].Reasons = append(vs[i].Reasons, mediafiles.Reason{Step: "wait", Rule: "dead_route", Effect: "hold",
			Detail: fmt.Sprintf("held until %s: the Downloader for it stalled and has not moved since", until.UTC().Format(time.RFC3339))})
	}
}
