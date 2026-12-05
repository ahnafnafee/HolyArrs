package downloads

import (
	"context"
	"database/sql"
	"log"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// releaseDecisionTx lets a Slot waiting in Review go once its download is
// gone (#1070): back to in_library with a good-enough File, better_wanted
// with a File below that, wanted without one. It returns where it went.
func releaseDecisionTx(tx *sql.Tx, slotID int64, reason string, by domain.Actor) (mediafiles.SlotState, error) {
	hasFile, goodEnough, err := mediafiles.SlotFileGoodTx(tx, slotID)
	if err != nil {
		return "", err
	}
	to := mediafiles.SlotWanted
	if hasFile {
		to = mediafiles.SlotBetterWanted
		if goodEnough {
			to = mediafiles.SlotInLibrary
		}
	}
	if err := mediafiles.MoveSlotTx(tx, slotID, to, reason, by); err != nil {
		return "", err
	}
	return to, mediafiles.ClearSlotDownloadTx(tx, slotID)
}

// releaseStuckDecisions frees Slots left in Review on a download that already
// ended (removed before #1070 was fixed), once per sync and cheaply: the
// query only finds rows that are stuck.
func (m *Manager) releaseStuckDecisions(ctx context.Context) {
	if m.Store == nil {
		return
	}
	ids, err := stuckReviewSlots(ctx, m.Store.Read())
	if err != nil {
		return
	}
	const reason = "its download was removed"
	for _, sid := range ids {
		var to mediafiles.SlotState
		err := m.Store.Write(ctx, func(tx *sql.Tx) error {
			state, _, _, err := mediafiles.SlotDownloadTx(tx, sid)
			if err != nil || state != string(mediafiles.SlotNeedsADecision) {
				return err
			}
			var e error
			to, e = releaseDecisionTx(tx, sid, reason, domain.System)
			return e
		})
		if err != nil {
			log.Printf("downloads: free a Review row whose download is gone: %v", err)
			continue
		}
		if to != "" {
			m.publish("slot", map[string]any{"id": sid, "state": to, "reason": reason})
		}
	}
}
