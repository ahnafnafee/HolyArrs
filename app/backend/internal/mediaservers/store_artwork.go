package mediaservers

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// artworkRow is what was last copied for one Plex item and kind.
type artworkRow struct {
	title      int64
	mark, name string
}

// artworkDone is what was copied on one server, by "ratingKey/kind".
func artworkDone(ctx context.Context, q database.Lister, serverID int64) (map[string]artworkRow, error) {
	rows, err := q.QueryContext(ctx, "SELECT rating_key, kind, title_id, mark, name FROM media_artwork WHERE media_server_id = ?", serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]artworkRow{}
	for rows.Next() {
		var rk, kind string
		var r artworkRow
		if err := rows.Scan(&rk, &kind, &r.title, &r.mark, &r.name); err != nil {
			return nil, err
		}
		out[rk+"/"+kind] = r
	}
	return out, rows.Err()
}

func markArtwork(ctx context.Context, s *database.Store, serverID int64, ratingKey, kind string, title int64, mark, name string, pinned bool) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO media_artwork (media_server_id, rating_key, kind, title_id, mark, name, pinned, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (media_server_id, rating_key, kind) DO UPDATE SET title_id = excluded.title_id, mark = excluded.mark,
				name = excluded.name, pinned = excluded.pinned, updated_at = excluded.updated_at`,
			serverID, ratingKey, kind, title, mark, name, pinned, database.FormatTime(time.Now().UTC()))
		return err
	})
}

// forgetArtwork drops what was copied.
func forgetArtwork(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM media_artwork")
	return err
}
