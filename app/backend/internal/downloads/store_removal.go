package downloads

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// pendingRemoval is a removal from the Downloader still to be done.
type pendingRemoval struct {
	id, downloader int64
	external       string
	pending        int64
}

// dueRemovals lists the removals whose wait is over, leaving out the ones the
// Downloader refused and the torrents Remove after seeding takes.
func (m *Manager) dueRemovals(ctx context.Context) []pendingRemoval {
	rows, err := m.Store.Read().QueryContext(ctx, `SELECT id, downloader_id, external_id, removal_pending FROM downloads
		WHERE removal_pending IS NOT NULL AND removal_pending != ? AND removal_refused = '' AND (removal_retry_at IS NULL OR removal_retry_at <= ?) ORDER BY id`,
		removalAfterSeeding, database.FormatTime(m.now()))
	if err != nil {
		return nil
	}
	defer rows.Close()
	var list []pendingRemoval
	for rows.Next() {
		var p pendingRemoval
		if rows.Scan(&p.id, &p.downloader, &p.external, &p.pending) == nil {
			list = append(list, p)
		}
	}
	return list
}

// waitingRemoval reads the removal still to be done for a download; ok is false
// when none waits.
func (m *Manager) waitingRemoval(ctx context.Context, id int64) (p pendingRemoval, ok bool) {
	err := m.Store.Read().QueryRowContext(ctx, "SELECT id, downloader_id, external_id, removal_pending FROM downloads WHERE id = ? AND removal_pending IS NOT NULL AND removal_pending != ?",
		id, removalAfterSeeding).Scan(&p.id, &p.downloader, &p.external, &p.pending)
	return p, err == nil
}

// removalLater records a failed removal. A refusal stops the tries until the
// person acts; any other failure waits longer after each try.
func (m *Manager) removalLater(ctx context.Context, id int64, refused string) {
	_ = m.Store.Write(ctx, func(tx *sql.Tx) error {
		if refused != "" {
			_, err := tx.Exec("UPDATE downloads SET removal_retry_at = NULL, removal_refused = ? WHERE id = ? AND removal_pending IS NOT NULL", refused, id)
			return err
		}
		var tries int
		if err := tx.QueryRow("SELECT removal_tries FROM downloads WHERE id = ?", id).Scan(&tries); err != nil {
			return err
		}
		tries++
		_, err := tx.Exec("UPDATE downloads SET removal_retry_at = ?, removal_tries = ?, removal_refused = '' WHERE id = ? AND removal_pending IS NOT NULL",
			database.FormatTime(m.now().Add(clearWaitAfter(tries))), tries, id)
		return err
	})
}

// removalAsked sets what a waiting removal does with the files, as the person
// chose, and makes it due now. It reports false when no removal waits.
func (m *Manager) removalAsked(ctx context.Context, id int64, deleteFiles bool) bool {
	var n int64
	_ = m.Store.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE downloads SET removal_pending = ?, removal_retry_at = NULL, removal_tries = 0, removal_refused = ''
			WHERE id = ? AND removal_pending IS NOT NULL AND removal_pending != ?`, deleteFiles, id, removalAfterSeeding)
		if err == nil {
			n, err = res.RowsAffected()
		}
		return err
	})
	return n == 1
}

// removalDone clears the pending client removal and its wait.
func (m *Manager) removalDone(ctx context.Context, id int64) {
	_ = m.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET removal_pending = NULL, removal_retry_at = NULL, removal_tries = 0, removal_refused = '' WHERE id = ?", id)
		return err
	})
}
