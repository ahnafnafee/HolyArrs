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

// RecordedSince says whether the Library wrote down a file at rel in a Library
// folder after at: an import, one by hand too, or a scan that took it in. A
// scan's note of a file that fills nothing does not count, an import replaces it.
func RecordedSince(ctx context.Context, db database.Querier, libraryFolderID int64, rel string, at time.Time) (ok bool, err error) {
	err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE lower(relative_path) = lower(?1) AND relative_path = ?1
		AND state IN ('present', 'missing') AND state = 'present' AND origin != 'found' AND added_at > ?2
		AND version_id IN (SELECT id FROM versions WHERE library_folder_id = ?3))`, rel, database.FormatTime(at), libraryFolderID).Scan(&ok)
	return ok, err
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
// to come, is being placed, or needs a person. A search again from its card
// counts too: when it finds nothing, the card is back with the file it had.
func SlotsWaiting(ctx context.Context, db *sql.DB, downloadID int64) (bool, error) {
	var ok bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM slots WHERE active_download_id = ? AND state IN ('downloading', 'importing', 'needs_a_decision', 'searching'))", downloadID).Scan(&ok)
	return ok, err
}

// SlotsOwed says whether a Slot of the download, in slotIDs, is still wanted
// and has no file, while no import of this download placed one for it. Its
// file may be in the download under a name nothing could be read from, so an
// automatic clean-up keeps the download, whatever its newest import says of
// the other Slots. One that another download fills now does not count. A
// Slot keeps pointing at a download that failed, so its own state tells.
func SlotsOwed(ctx context.Context, db *sql.DB, downloadID int64, slotIDs []int64) (bool, error) {
	var ok bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (`+waitingSlotsSQL+`) w JOIN slots o ON o.id = w.id
		WHERE (COALESCE(o.active_download_id, ?1) = ?1 OR o.state NOT IN ('downloading', 'stalled', 'importing', 'needs_a_decision'))
		AND NOT EXISTS (SELECT 1 FROM imports i, json_each(i.result) r, json_each(i.plan, '$[' || r.key || '].target_slot_ids') t
			WHERE i.download_id = ?1 AND json_extract(r.value, '$.outcome') = 'placed' AND t.value = o.id))`,
		downloadID, slotList(slotIDs)).Scan(&ok)
	return ok, err
}
