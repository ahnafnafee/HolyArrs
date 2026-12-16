package requests

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
)

// Jellyfin and Emby favourites: what the media servers are told to mark.

// favouriteFor is how long an arrived title is tried before it is let go (a
// server that never lists it, or a person who may not see its library).
const favouriteFor = 30 * 24 * time.Hour

// FavouriteList is the media servers' side of favourites: the requested
// movies and shows that arrived since each person turned it on, while the
// owner allows it, and whether a person still asks for a title.
func FavouriteList(s *database.Store) mediaservers.Favourites {
	return mediaservers.Favourites{
		Wanted: func(ctx context.Context) ([]mediaservers.Favourite, error) {
			q := s.Read()
			set, err := ReadSettings(ctx, q)
			if err != nil || !set.MediaFavourites {
				return nil, err
			}
			rows, err := q.QueryContext(ctx, `SELECT p.user_id, a.id, a.title_id FROM asks a
				JOIN ask_people p ON p.ask_id = a.id JOIN media_favourite_people f ON f.user_id = p.user_id
				WHERE a.state = 'available' AND a.title_id IS NOT NULL AND a.kind IN ('movie', 'show')
				AND COALESCE(a.available_at, '') >= f.since AND COALESCE(a.available_at, '') >= ?
				ORDER BY a.id, p.user_id`, database.FormatTime(time.Now().UTC().Add(-favouriteFor)))
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			var out []mediaservers.Favourite
			for rows.Next() {
				var f mediaservers.Favourite
				if err := rows.Scan(&f.UserID, &f.AskID, &f.TitleID); err != nil {
					return nil, err
				}
				out = append(out, f)
			}
			return out, rows.Err()
		},
		Still: func(ctx context.Context, userID, titleID, askID int64) (int64, error) {
			var id int64
			err := s.Read().QueryRowContext(ctx, `SELECT a.id FROM asks a JOIN ask_people p ON p.ask_id = a.id
				WHERE p.user_id = ? AND a.title_id = ? AND a.id <> ? AND a.state <> 'turned_down' LIMIT 1`, userID, titleID, askID).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				return 0, nil
			}
			return id, err
		},
	}
}

// favouritesOn says whether the person turned favourites on.
func favouritesOn(ctx context.Context, q *sql.DB, userID int64) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM media_favourite_people WHERE user_id = ?", userID).Scan(&n)
	return n > 0, err
}

// saveFavouritesOn keeps the person's switch; saving it on while it is on
// keeps the first time. Off and on again starts from now.
func saveFavouritesOn(ctx context.Context, s *database.Store, userID int64, on bool, at time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if !on {
			_, err := tx.Exec("DELETE FROM media_favourite_people WHERE user_id = ?", userID)
			return err
		}
		_, err := tx.Exec("INSERT INTO media_favourite_people (user_id, since) VALUES (?, ?) ON CONFLICT (user_id) DO NOTHING", userID, database.FormatTime(at))
		return err
	})
}

// favouriteServer names the kind of favourite-marking server the person has an
// account on ("Jellyfin" or "Emby"), or "". Jellyfin wins when both apply.
func favouriteServer(ctx context.Context, q *sql.DB, userID int64) (string, error) {
	kinds, err := mediaservers.FavouriteKinds(ctx, q)
	if err != nil || len(kinds) == 0 {
		return "", err
	}
	links, err := accounts.LinksOfPerson(ctx, q, userID)
	if err != nil {
		return "", err
	}
	has := map[string]bool{}
	for _, l := range links {
		has[l.Provider] = true
	}
	for _, k := range []string{"jellyfin", "emby"} {
		if has[k] && kinds[k] {
			return map[string]string{"jellyfin": "Jellyfin", "emby": "Emby"}[k], nil
		}
	}
	return "", nil
}
