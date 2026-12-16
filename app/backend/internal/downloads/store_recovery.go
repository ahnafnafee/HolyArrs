package downloads

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

// endedDownloadSQL is the SQL that says the Download named by id is gone or over:
// it is not one the sync still follows.
func endedDownloadSQL(id string) string {
	return "NOT EXISTS (SELECT 1 FROM downloads dd WHERE dd.id = " + id + " AND dd.state IN (" + activeStates + "))"
}

// endedDownloads says which of the Downloads are gone or over.
func endedDownloads(ctx context.Context, db *sql.DB, ids []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	list := make([]string, len(ids))
	for i, id := range ids {
		list[i] = strconv.FormatInt(id, 10)
	}
	rows, err := db.QueryContext(ctx, "SELECT id FROM downloads WHERE state IN ("+activeStates+") AND id IN ("+strings.Join(list, ",")+")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	live := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		live[id] = true
	}
	for _, id := range ids {
		out[id] = !live[id]
	}
	return out, rows.Err()
}

// sendPending says a send of the Release for the Slot is still open at a
// Downloader, so its outcome is unknown.
func sendPending(ctx context.Context, db *sql.DB, slotID, releaseID int64) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM downloader_attempts a WHERE a.state = 'pending' AND a.release_id = ?
		AND EXISTS (SELECT 1 FROM json_each(a.slot_snapshots) y WHERE json_extract(y.value, '$.id') = ?)`, releaseID, slotID).Scan(&n)
	return n > 0, err
}
