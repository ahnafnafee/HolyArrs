package mediaservers

import (
	"context"
	"time"
)

// WatchedWhen answers when the person last watched each title, by title id,
// from their linked accounts, Trakt and Simkl. A play without a date counts
// as watched with an unknown date: the zero time. Off, or a
// person with no linked account, answers nothing. The second answer says the
// person has an account linked (or history from Trakt or Simkl). The owner's own extras
// (Kodi, marks set here) are left out, as in RecentShows.
func WatchedWhen(ctx context.Context, q watchReader, userID int64) (map[int64]time.Time, bool, error) {
	out := map[int64]time.Time{}
	if userID == 0 || !WatchHistoryOn(ctx, q) {
		return out, false, nil
	}
	mine, err := accountsOf(ctx, q, userID)
	if err != nil {
		return nil, false, err
	}
	query := "SELECT title_id, last_watched_at FROM trakt_watch_state WHERE user_id = ? UNION ALL SELECT title_id, last_watched_at FROM simkl_watch_state WHERE user_id = ?"
	args := []any{userID, userID}
	for _, a := range mine {
		query += " UNION ALL SELECT title_id, last_watched_at FROM watch_state WHERE media_server_id = ? AND account_key = ?"
		args = append(args, a.server, a.key)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var at *string
		if err := rows.Scan(&id, &at); err != nil {
			return nil, false, err
		}
		var when time.Time
		if at != nil && len(*at) >= 10 {
			when, _ = time.Parse("2006-01-02", (*at)[:10])
		}
		if cur, ok := out[id]; !ok || when.After(cur) {
			out[id] = when
		}
	}
	return out, len(mine) > 0 || len(out) > 0, rows.Err()
}
