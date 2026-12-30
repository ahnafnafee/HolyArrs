package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
)

// SlotStillEmptyTx is true while the slot belongs to the version, holds no
// file and is not removed.
func SlotStillEmptyTx(ctx context.Context, tx *sql.Tx, slotID, versionID int64) (bool, error) {
	var free int
	err := tx.QueryRowContext(ctx, "SELECT count(*) FROM slots WHERE id = ? AND version_id = ? AND file_id IS NULL AND state != 'removed'", slotID, versionID).Scan(&free)
	return free > 0, err
}

// SlotStillEmpty is SlotStillEmptyTx outside a transaction.
func SlotStillEmpty(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, slotID, versionID int64) (bool, error) {
	var free int
	err := db.QueryRowContext(ctx, "SELECT count(*) FROM slots WHERE id = ? AND version_id = ? AND file_id IS NULL AND state != 'removed'", slotID, versionID).Scan(&free)
	return free > 0, err
}

// SetReleaseNameTx sets the release name a file is shown with.
func SetReleaseNameTx(ctx context.Context, tx *sql.Tx, fileID int64, release string) error {
	_, err := tx.ExecContext(ctx, "UPDATE files SET release_name = ? WHERE id = ?", release, fileID)
	return err
}

// AdoptedFilesOnItems are the adopted, unprotected Files that fill a Slot of
// one of these Items in a Version.
func AdoptedFilesOnItems(ctx context.Context, tx *sql.Tx, versionID int64, itemIDs []int64) ([]int64, error) {
	raw, _ := json.Marshal(itemIDs)
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT f.id FROM slots s JOIN files f ON f.id = s.file_id
		WHERE s.version_id = ? AND s.item_id IN (SELECT value FROM json_each(?)) AND f.origin = 'adopted' AND f.protected = 0`, versionID, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
