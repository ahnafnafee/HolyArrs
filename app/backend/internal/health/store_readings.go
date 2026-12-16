package health

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// storeReading keeps the first reading of a day and drops those before oldest.
func storeReading(ctx context.Context, s *database.Store, path, day string, free int64, oldest string) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("INSERT INTO disk_readings (path, day, free_bytes) VALUES (?, ?, ?) ON CONFLICT (path, day) DO NOTHING", path, day, free); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM disk_readings WHERE day < ?", oldest)
		return err
	})
}

func readingsSince(ctx context.Context, q *sql.DB, path, since string) (*sql.Rows, error) {
	return q.QueryContext(ctx, "SELECT day, free_bytes FROM disk_readings WHERE path = ? AND day >= ?", path, since)
}
