package downloads

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// noteCause stores a Test's line as the last error of a Downloader that
// failed, so health names the cause the Test found.
func (m *Manager) noteCause(ctx context.Context, id int64, line string) {
	_ = m.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloaders SET last_error = ? WHERE id = ? AND state <> 'ok' AND last_error <> ''", line, id)
		return err
	})
}

// noteCategory records a missing category as the last error only, with no
// back-off and no change of state.
func (m *Manager) noteCategory(ctx context.Context, id int64, cause error) {
	_ = m.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloaders SET last_error = ? WHERE id = ?", firstLine(cause.Error()), id)
		return err
	})
}

// categoryFound is a check's good answer: every category is there, so a stored
// missing-category line goes too, then the back-off ends.
func (m *Manager) categoryFound(ctx context.Context, d domain.Downloader) {
	if doctor.OfText(d.LastError) == doctor.Category {
		_ = m.Store.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE downloaders SET last_error = '' WHERE id = ?", d.ID)
			return err
		})
		d.LastError = ""
		m.publish("downloader", map[string]any{"id": d.ID, "state": d.State})
	}
	m.downloaderOK(ctx, d)
}

// closeRemovedSends closes pending sends to a Downloader that was removed. It
// looks first: even a write that changes nothing makes Home build again.
func (m *Manager) closeRemovedSends(ctx context.Context, now time.Time) {
	const where = " WHERE state = 'pending' AND downloader_id IN (SELECT id FROM downloaders WHERE removed = 1)"
	var found bool
	err := m.Store.Read().QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM downloader_attempts"+where+")").Scan(&found)
	if err == nil && found {
		err = m.Store.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "UPDATE downloader_attempts SET state = 'resolved', updated_at = ?"+where, now.Format(time.RFC3339Nano))
			return err
		})
	}
	if err != nil {
		log.Printf("downloads: could not close sends to removed Downloaders: %v", err)
	}
}
