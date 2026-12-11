package mediafiles

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// IndefiniteHold is a Slot held with no end time, with the release policy
// provider its Version's profile selects now ("" for none).
type IndefiniteHold struct {
	SlotID, ReleaseID int64
	Selected          string
}

// IndefiniteHolds lists the Slots held with no end time. A hold settled by
// stock rules always has one.
func IndefiniteHolds(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]IndefiniteHold, error) {
	rows, err := q.QueryContext(ctx, `SELECT s.id, s.held_release_id, COALESCE(CAST(json_extract(pr.body, '$.release_policy') AS TEXT), '')
		FROM slots s JOIN versions v ON v.id = s.version_id JOIN pick_rules pr ON pr.id = v.pick_rules_id
		WHERE s.state = 'held' AND s.held_release_id IS NOT NULL AND s.next_try_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IndefiniteHold
	for rows.Next() {
		var h IndefiniteHold
		if err := rows.Scan(&h.SlotID, &h.ReleaseID, &h.Selected); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// SetSlotHeldIndefinitelyTx makes a Slot hold a Release with no end time, in
// the caller's transaction.
func SetSlotHeldIndefinitelyTx(tx *sql.Tx, slotID, releaseID int64) error {
	_, err := tx.Exec(`UPDATE slots SET held_release_id = ?, next_try_at = NULL WHERE id = ?`, releaseID, slotID)
	return err
}

// SlotReleasePolicyTx is the release policy provider the Slot's Version's
// profile selects now ("" for none), read in the caller's transaction.
func SlotReleasePolicyTx(tx *sql.Tx, slotID int64) (string, error) {
	var selected string
	err := tx.QueryRow(`SELECT COALESCE(CAST(json_extract(pr.body, '$.release_policy') AS TEXT), '')
		FROM slots s JOIN versions v ON v.id = s.version_id JOIN pick_rules pr ON pr.id = v.pick_rules_id WHERE s.id = ?`, slotID).Scan(&selected)
	return selected, err
}

// SlotReleasePolicy is SlotReleasePolicyTx outside a transaction.
func SlotReleasePolicy(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, slotID int64) (string, error) {
	var selected string
	err := q.QueryRowContext(ctx, `SELECT COALESCE(CAST(json_extract(pr.body, '$.release_policy') AS TEXT), '')
		FROM slots s JOIN versions v ON v.id = s.version_id JOIN pick_rules pr ON pr.id = v.pick_rules_id WHERE s.id = ?`, slotID).Scan(&selected)
	return selected, err
}

// SlotStillDueTx says, in the caller's transaction, that the Slot still holds
// the Release with a timed wait that is over at now.
func SlotStillDueTx(tx *sql.Tx, slotID, releaseID int64, now time.Time) (bool, error) {
	var due bool
	err := tx.QueryRow(`SELECT held_release_id = ? AND state = 'held' AND next_try_at IS NOT NULL AND next_try_at <= ? FROM slots WHERE id = ?`,
		releaseID, database.FormatTime(now), slotID).Scan(&due)
	return due, err
}
