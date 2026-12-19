package downloads

import (
	"context"
	"database/sql"
	"encoding/json"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// newerTriesElsewhere adds to latest the newest try on another Downloader
// for each Slot a failed download of ds is on. ?client= reads one
// Downloader's rows, so without it a row the full view shows as replaced
// would flip back to a problem. Rows the list leaves out (cleaned, vanished)
// do not count, as in the full view. On a read error the view keeps what it has.
func newerTriesElsewhere(ctx context.Context, db *sql.DB, latest map[int64]int64, client int64, groups ...[]domain.Download) {
	var ids []int64
	from := int64(-1)
	for _, ds := range groups {
		for _, d := range ds {
			if d.State != "failed" && d.State != "vanished" {
				continue
			}
			ids = append(ids, d.SlotIDs...)
			if from < 0 || d.ID < from {
				from = d.ID
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	list, _ := json.Marshal(ids)
	rs, err := db.QueryContext(ctx, `SELECT j.value, MAX(d.id) FROM downloads d, json_each(d.slot_ids) j
		WHERE d.id > ? AND d.downloader_id <> ? AND d.state NOT IN ('cleaned', 'vanished')
		AND j.value IN (SELECT value FROM json_each(?)) GROUP BY j.value`, from, client, string(list))
	if err != nil {
		return
	}
	defer rs.Close()
	for rs.Next() {
		var slot, id int64
		if rs.Scan(&slot, &id) == nil && id > latest[slot] {
			latest[slot] = id
		}
	}
}
