package downloads

import (
	"context"
	"database/sql"
	"errors"
	"log"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

const turnedDownWhileWaiting = "the Release was turned down before it was sent"

// OnTurnedDown frees the Slots whose send still waits for a Release that was
// just turned down, so they can be searched again at once.
func (m *Manager) OnTurnedDown(ctx context.Context, releaseID int64, by domain.Actor) {
	m.letGoTurnedDown(ctx, releaseID, 0, by)
}

func (m *Manager) letGoTurnedDown(ctx context.Context, releaseID, jobID int64, by domain.Actor) {
	if err := m.freeTurnedDown(ctx, releaseID, jobID, by); err != nil {
		log.Printf("downloads: could not free the Slots of turned-down Release %d: %v", releaseID, err)
	}
}

// freeTurnedDown puts every Slot chosen for a Release it is now turned down for
// back to wanted. A send that may have reached a Downloader is left to finish:
// one with an unknown outcome, and one a running grab Job other than jobID is
// making. A Job passes its own id, before it sends and after, and answers only
// for its own copy when another copy's Job runs too.
func (m *Manager) freeTurnedDown(ctx context.Context, releaseID, jobID int64, by domain.Actor) error {
	var rel domain.Release
	if err := database.Get(ctx, m.Store.Read(), "releases", releaseID, &rel); errors.Is(err, database.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if rel.State != "turned_down" && len(sources.TurnedDownSlots(rel)) == 0 {
		return nil // nearly every grab ends here, without a write
	}
	freed := map[int64]mediafiles.SlotState{}
	err := m.Store.Write(ctx, func(tx *sql.Tx) error {
		var rel domain.Release
		if err := database.Get(ctx, tx, "releases", releaseID, &rel); err != nil {
			return err
		}
		slots, err := waitingSlotsTx(ctx, tx, releaseID, jobID)
		if err != nil {
			return err
		}
		for _, id := range slots {
			if !sources.TurnedDownFor(rel, id) {
				continue
			}
			to, ok, err := freeChosenTx(ctx, tx, id, releaseID, turnedDownWhileWaiting, by)
			if err != nil {
				return err
			}
			if ok {
				freed[id] = to
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for id, to := range freed {
		m.publish("slot", map[string]any{"id": id, "state": to, "reason": turnedDownWhileWaiting})
	}
	return nil
}
