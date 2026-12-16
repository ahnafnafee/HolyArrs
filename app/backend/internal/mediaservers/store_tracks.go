package mediaservers

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// tracksDone is the files already set on one server, with the lists they
// were set for.
func tracksDone(ctx context.Context, q database.Lister, serverID int64) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT part_key, choice FROM media_tracks WHERE media_server_id = ?", serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, c string
		if err := rows.Scan(&k, &c); err != nil {
			return nil, err
		}
		out[k] = c
	}
	return out, rows.Err()
}

func markTracks(ctx context.Context, s *database.Store, serverID int64, part, choice string) error {
	return s.Write(context.WithoutCancel(ctx), func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO media_tracks(media_server_id, part_key, choice, set_at) VALUES (?, ?, ?, ?) ON CONFLICT(media_server_id, part_key) DO UPDATE SET choice = excluded.choice, set_at = excluded.set_at",
			serverID, part, choice, database.FormatTime(time.Now().UTC()))
		return err
	})
}

// trackMark is what a pass remembers of one item it has looked at: the stamp
// the server gave it then, and the lists it was looked at for.
type trackMark struct {
	stamp, choice string
}

// trackItemsDone is the items already looked at on one server, with the stamp
// each had and the lists it was looked at for.
func trackItemsDone(ctx context.Context, q database.Lister, serverID int64) (map[string]trackMark, error) {
	rows, err := q.QueryContext(ctx, "SELECT item_key, stamp, choice FROM media_track_items WHERE media_server_id = ?", serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]trackMark{}
	for rows.Next() {
		var k string
		var m trackMark
		if err := rows.Scan(&k, &m.stamp, &m.choice); err != nil {
			return nil, err
		}
		out[k] = m
	}
	return out, rows.Err()
}

func markTrackItem(ctx context.Context, s *database.Store, serverID int64, item, stamp, choice string) error {
	return s.Write(context.WithoutCancel(ctx), func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO media_track_items(media_server_id, item_key, stamp, choice, looked_at) VALUES (?, ?, ?, ?, ?) ON CONFLICT(media_server_id, item_key) DO UPDATE SET stamp = excluded.stamp, choice = excluded.choice, looked_at = excluded.looked_at",
			serverID, item, stamp, choice, database.FormatTime(time.Now().UTC()))
		return err
	})
}
