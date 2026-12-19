package downloads

import (
	"context"
	"database/sql"
	"time"
)

// lastFinished is when a download on a Downloader last finished; zero when
// none did or it cannot be read.
func lastFinished(ctx context.Context, db *sql.DB, downloaderID int64) time.Time {
	var at sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT MAX(finished_at) FROM downloads WHERE downloader_id = ?", downloaderID).Scan(&at); err != nil {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339Nano, at.String)
	return t
}
