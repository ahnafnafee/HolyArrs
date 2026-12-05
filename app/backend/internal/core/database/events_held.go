package database

import (
	"context"
	"database/sql"
	"encoding/json"
)

// HeldSubtitles lists the subtitles the newest file_held event of a File
// says went with it to the holding path to.
func (s *Store) HeldSubtitles(ctx context.Context, fileID int64, to string) []string {
	var raw sql.NullString
	_ = s.ReadEvents().QueryRowContext(ctx, `SELECT json_extract(data, '$.subtitles') FROM events
		WHERE kind = 'file_held' AND json_extract(data, '$.file_id') = ? AND json_extract(data, '$.to') = ? ORDER BY id DESC LIMIT 1`,
		fileID, to).Scan(&raw)
	var subs []string
	if raw.Valid {
		_ = json.Unmarshal([]byte(raw.String), &subs)
	}
	return subs
}
