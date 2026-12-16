package jobs

import (
	"context"
	"database/sql"
)

// LiveResults is what each queued or running Job of kind has kept so far,
// as stored, by the id of its subject.
func LiveResults(ctx context.Context, db *sql.DB, kind string) (map[int64][]byte, error) {
	rows, err := db.QueryContext(ctx, `SELECT json_extract(subject, '$.id'), result FROM jobs
		WHERE kind = ? AND state IN ('queued', 'running') AND subject IS NOT NULL AND result IS NOT NULL`, kind)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64][]byte{}
	for rows.Next() {
		var id int64
		var result []byte
		if err := rows.Scan(&id, &result); err != nil {
			return nil, err
		}
		out[id] = result
	}
	return out, rows.Err()
}
