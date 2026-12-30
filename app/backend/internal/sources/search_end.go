package sources

import (
	"context"
	"database/sql"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// endSearch rests a Slot whose search picked nothing. One that is no longer
// searching got its file or a release another way while the search ran (a
// person's pick, a pack that holds it): it stays as it is. untie also lets go
// of the download the Slot still names.
func (s *Searcher) endSearch(ctx context.Context, slotID int64, to mediafiles.SlotState, reason string, untie bool, by domain.Actor) error {
	moved := false
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		moved = false
		st, err := slotStateTx(tx, slotID)
		if err != nil || st != mediafiles.SlotSearching {
			return err
		}
		if err := mediafiles.MoveSlotTx(tx, slotID, to, reason, by); err != nil {
			return err
		}
		moved = true
		if untie {
			return mediafiles.ClearSlotDownloadTx(tx, slotID)
		}
		return nil
	})
	if err == nil && moved {
		s.publish("slot", map[string]any{"id": slotID, "state": to, "reason": reason})
	}
	return err
}
