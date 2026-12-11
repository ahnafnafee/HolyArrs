package sources

import (
	"context"
	"database/sql"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

type policyHold struct {
	slotID, releaseID int64
	provider, chosen  string
}

// policyHolds lists the indefinite holds a provider owns in its Release's verdict.
func policyHolds(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]policyHold, error) {
	holds, err := mediafiles.IndefiniteHolds(ctx, q)
	if err != nil {
		return nil, err
	}
	owners := map[int64]map[int64]string{}
	var out []policyHold
	for _, h := range holds {
		own, ok := owners[h.ReleaseID]
		if !ok {
			if own, err = policyOwners(ctx, q, h.ReleaseID); err != nil {
				return nil, err
			}
			owners[h.ReleaseID] = own
		}
		if p := own[h.SlotID]; p != "" {
			out = append(out, policyHold{h.SlotID, h.ReleaseID, p, h.Selected})
		}
	}
	return out, nil
}

// RequeueReleasePolicyHolds sends Slots held indefinitely by a release-policy
// provider back to looking when that provider is no longer available (removed,
// disabled by the owner, replaced or its grant gone) or its profile no longer
// selects it. available reads persistent install and grant state, so a provider
// that is only down keeps its holds. Slots held by a timed or independent hold
// stay as they are. Nothing is sent to a Downloader: the Slots are searched
// again like any other wanted Slot. With no such hold nothing is written.
func (s *Searcher) RequeueReleasePolicyHolds(ctx context.Context, available func(string) bool) error {
	if holds, err := policyHolds(ctx, s.Store.Read()); err != nil || len(holds) == 0 {
		return err
	}
	type freed struct{ slotID, releaseID int64 }
	var done []freed
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		done = done[:0]
		holds, err := policyHolds(ctx, tx)
		if err != nil {
			return err
		}
		live := map[string]bool{}
		for _, h := range holds {
			ok, seen := live[h.provider]
			if !seen {
				ok = available != nil && available(h.provider)
				live[h.provider] = ok
			}
			if ok && h.chosen == h.provider {
				continue
			}
			if err := unholdTx(tx, h.releaseID, "release policy hold ended", domain.System, h.slotID); err != nil {
				return err
			}
			if err := dropPolicyHoldTx(tx, h.releaseID, h.slotID); err != nil {
				return err
			}
			// A Release no Slot holds any more stops being held; one still held for another Slot keeps its state and wait.
			if left, err := mediafiles.SlotsHeldBy(tx, h.releaseID); err != nil {
				return err
			} else if len(left) == 0 {
				if err := passOverHeldReleaseTx(tx, h.releaseID, domain.System); err != nil {
					return err
				}
			}
			done = append(done, freed{h.slotID, h.releaseID})
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, d := range done {
		if st, err := mediafiles.SlotStateOf(ctx, s.Store.Read(), d.slotID); err == nil {
			s.publish("slot", map[string]any{"id": d.slotID, "state": st, "reason": "release policy hold ended"})
		}
	}
	return nil
}
