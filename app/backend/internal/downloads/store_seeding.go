package downloads

import (
	"context"
	"database/sql"
	"errors"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

const (
	seedCandidatesWhere = `state = 'finished' AND release_id IS NOT NULL AND (removal_pending IS NULL OR removal_pending = ?) AND downloader_id IN (
		SELECT id FROM downloaders WHERE protocol = 'torrent' AND after_import = 'remove' AND removed = 0 AND state != 'disabled'
	) ORDER BY downloader_id, id`
	seedRefusedSQL = "SELECT id FROM downloads WHERE state = 'finished' AND removal_pending = ?"
	// Repeating activeStates lets SQLite match the downloads_downloader_active partial index without ANALYZE.
	deadCandidatesWhere = `state IN (` + activeStates + `) AND state IN ('downloading', 'stalled') AND downloader_id IN (
		SELECT id FROM downloaders WHERE protocol = 'torrent' AND removed = 0) ORDER BY downloader_id, id`
)

// seedCandidates lists the finished torrents HolyArrs grabbed, on Downloaders
// set to remove after seeding, and which of them were refused
// (removalAfterSeeding). Whether their import is done is asked of
// mediafiles.ImportSettled, or ImportRefused for the refused ones.
func seedCandidates(ctx context.Context, db *sql.DB) ([]domain.Download, map[int64]bool, error) {
	list, err := database.Select[domain.Download](ctx, db, "downloads", seedCandidatesWhere, removalAfterSeeding)
	if err != nil || len(list) == 0 {
		return list, nil, err
	}
	rows, err := db.QueryContext(ctx, seedRefusedSQL, removalAfterSeeding)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	refused := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, nil, err
		}
		refused[id] = true
	}
	return list, refused, rows.Err()
}

// markRefusedTx marks a finished torrent whose import was refused for Remove
// after seeding. It reports false when the row is no longer finished or a
// removal is already under way.
func markRefusedTx(tx *sql.Tx, id int64) (bool, error) {
	res, err := tx.Exec("UPDATE downloads SET removal_pending = ? WHERE id = ? AND state = 'finished' AND removal_pending IS NULL", removalAfterSeeding, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// markSeeded ends a finished download as cleaned, with the client removal
// queued in removal_pending, so a client that is down is asked again on a
// later sync. It reports false when the row is no longer finished.
func markSeeded(tx *sql.Tx, next *domain.Download, deleteFiles bool) (bool, error) {
	if err := database.UpdateWhere(tx, "downloads", next, domain.System, "state = 'finished'"); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	_, err := tx.Exec("UPDATE downloads SET removal_pending = ? WHERE id = ?", deleteFiles, next.ID)
	return err == nil, err
}

// deadCandidates lists the torrents still downloading on Downloaders that may
// change what they hold.
func deadCandidates(ctx context.Context, db *sql.DB) ([]domain.Download, error) {
	return database.Select[domain.Download](ctx, db, "downloads", deadCandidatesWhere)
}

// categoryMoved reports whether the download was already moved to its
// category after import.
func (m *Manager) categoryMoved(ctx context.Context, id int64) (bool, error) {
	var at sql.NullString
	err := m.Store.Read().QueryRowContext(ctx, "SELECT category_moved_at FROM downloads WHERE id = ?", id).Scan(&at)
	return at.Valid, err
}

// markCategoryMoved records that the download was moved after import.
func (m *Manager) markCategoryMoved(ctx context.Context, id int64) error {
	return m.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET category_moved_at = ? WHERE id = ? AND category_moved_at IS NULL", database.FormatTime(m.now()), id)
		return err
	})
}
