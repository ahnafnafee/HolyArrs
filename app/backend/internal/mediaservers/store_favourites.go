package mediaservers

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// favouriteRow is one title handled for a person on one server.
type favouriteRow struct {
	user, server, title, ask int64
	account, item            string
	marked                   bool
}

func favouriteDone(ctx context.Context, q *sql.DB, user, server, title int64) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM media_favourites WHERE user_id = ? AND server_id = ? AND title_id = ?", user, server, title).Scan(&n)
	return n > 0, err
}

func saveFavourite(ctx context.Context, s *database.Store, r favouriteRow, at time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO media_favourites (user_id, server_id, title_id, ask_id, account_id, item_id, marked, added_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (user_id, server_id, title_id) DO NOTHING`,
			r.user, r.server, r.title, r.ask, r.account, r.item, r.marked, database.FormatTime(at))
		return err
	})
}

func favouritesOfAsk(ctx context.Context, q *sql.DB, user, ask int64) ([]favouriteRow, error) {
	rows, err := q.QueryContext(ctx, "SELECT user_id, server_id, title_id, ask_id, account_id, item_id, marked FROM media_favourites WHERE user_id = ? AND ask_id = ?", user, ask)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []favouriteRow
	for rows.Next() {
		var r favouriteRow
		if err := rows.Scan(&r.user, &r.server, &r.title, &r.ask, &r.account, &r.item, &r.marked); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func moveFavourite(ctx context.Context, s *database.Store, r favouriteRow, ask int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE media_favourites SET ask_id = ? WHERE user_id = ? AND server_id = ? AND title_id = ?", ask, r.user, r.server, r.title)
		return err
	})
}

func dropFavourite(ctx context.Context, s *database.Store, r favouriteRow) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM media_favourites WHERE user_id = ? AND server_id = ? AND title_id = ?", r.user, r.server, r.title)
		return err
	})
}

// FavouriteKinds lists the favourite-marking kinds ("jellyfin", "emby") that
// have at least one enabled server.
func FavouriteKinds(ctx context.Context, q *sql.DB) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT DISTINCT kind FROM media_servers WHERE enabled = 1 AND kind IN ('jellyfin', 'emby')")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out[k] = true
	}
	return out, rows.Err()
}
