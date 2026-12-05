package downloads

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// replacedMoved reports whether the download was already moved after its files were replaced.
func (m *Manager) replacedMoved(ctx context.Context, id int64) (bool, error) {
	var at sql.NullString
	err := m.Store.Read().QueryRowContext(ctx, "SELECT replaced_moved_at FROM downloads WHERE id = ?", id).Scan(&at)
	return at.Valid, err
}

// markReplacedMoved records that the download was moved after its files were replaced.
func (m *Manager) markReplacedMoved(ctx context.Context, id int64) error {
	return m.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET replaced_moved_at = ? WHERE id = ? AND replaced_moved_at IS NULL", database.FormatTime(m.now()), id)
		return err
	})
}
