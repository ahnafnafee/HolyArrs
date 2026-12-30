package downloads

import (
	"context"
	"database/sql"
	"log"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A failed search drops active_download_id before asking for review.
// Match the same latest attempt shown on the decision card, and only
// when the chosen release still identifies that failed attempt.
func detachedFailureTx(tx *sql.Tx, sid, id int64) (bool, error) {
	var key decisionKey
	err := key.scan(tx.QueryRow("SELECT "+decisionFields+" AND s.id = ? AND s.active_download_id IS NULL", sid))
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return key.download.Valid && key.download.Int64 == id && key.chosen.Valid && key.chosen == key.release &&
		strings.HasPrefix(key.reason, "the download failed and no other Release passed the Pick rules"), nil
}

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

// waitNotReplacedTx leaves a Slot whose download was removed in the Downloader
// to a person. The download is over, so the Slot lets it go: releaseStuckDecisions
// would else take the card for a stuck one and end the wait on the next sync.
func waitNotReplacedTx(tx *sql.Tx, slotID int64, reason string, by domain.Actor) error {
	if err := mediafiles.MoveSlotTx(tx, slotID, mediafiles.SlotNeedsADecision, reason+"; not replaced (setting)", by); err != nil {
		return err
	}
	return mediafiles.ClearSlotDownloadTx(tx, slotID)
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
