package mediafiles

import (
	"context"
	"database/sql"
	"path/filepath"
)

// UnmatchedWaiting lists, per download, the videos any import of it left
// alone because no episode of the show fits them (a pack with more episodes
// than the show lists, #2571), minus those a later import placed by hand.
// Cleanup keeps such a download: it holds the only copy of those files.
// Downloads with none are left out.
func UnmatchedWaiting(ctx context.Context, db *sql.DB, downloadIDs []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	if len(downloadIDs) == 0 {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT i.download_id, json_extract(st.value, '$.source_file')
		FROM imports i, json_each(i.plan) st
		WHERE i.download_id IN (SELECT value FROM json_each(?1))
		AND json_extract(st.value, '$.unmatched') = 1
		AND NOT EXISTS (SELECT 1 FROM imports j, json_each(j.result) r WHERE j.id > i.id
			AND json_extract(r.value, '$.source_file') = json_extract(st.value, '$.source_file')
			AND json_extract(r.value, '$.outcome') = 'placed')
		ORDER BY 1, 2`, slotList(downloadIDs))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var src string
		if err := rows.Scan(&id, &src); err != nil {
			return out, err
		}
		out[id] = append(out[id], filepath.Base(src))
	}
	return out, rows.Err()
}
