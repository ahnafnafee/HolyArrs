package downloads

import (
	"context"
	"database/sql"
)

// saveFilesSeen stores the files a Download's torrent lists, with progress,
// while the Download is still active.
func (m *Manager) saveFilesSeen(ctx context.Context, id int64, files string) error {
	return m.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE downloads SET files_seen = ? WHERE id = ? AND state IN ("+activeStates+")", files, id)
		return err
	})
}
