package mediafiles

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// ImportsBefore says whether an import of the download started before at, and
// whether one of those placed at least one file (done, or partly done). Rows
// hold their time to the nanosecond at a fixed width, so text compares exactly.
func ImportsBefore(ctx context.Context, db database.Querier, downloadID int64, at time.Time) (found, placed bool, err error) {
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) > 0, COALESCE(SUM(state IN ('done', 'partly_done')), 0) > 0 FROM imports
		WHERE download_id = ? AND created_at < ?`, downloadID, at.UTC().Format("2006-01-02T15:04:05.000000000Z")).Scan(&found, &placed)
	return found, placed, err
}

// SettleNewestImport gives the newest import of a download whose episodes were
// imported one by one the state of the whole: done, or partly done.
func SettleNewestImport(ctx context.Context, st *database.Store, downloadID int64, all bool) error {
	state := "partly_done"
	if all {
		state = "done"
	}
	return st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE imports SET state = ? WHERE id = (SELECT MAX(id) FROM imports WHERE download_id = ?)
			AND state IN ('done', 'partly_done', 'rejected')`, state, downloadID)
		return err
	})
}

// SlotsWaiting says whether a Slot still waits for the download: its file is
// to come, is being placed, or needs a person.
func SlotsWaiting(ctx context.Context, db *sql.DB, downloadID int64) (bool, error) {
	var ok bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM slots WHERE active_download_id = ? AND state IN ('downloading', 'importing', 'needs_a_decision'))", downloadID).Scan(&ok)
	return ok, err
}
