package mediaservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// simklSeenKey keeps, per person, Simkl's activities stamp of their last
// whole read that was kept. It is written with the rows, so a read that kept
// nothing (watch history off) is read again; turning watch history off, or
// a person's switch off, forgets it.
const simklSeenKey = "simkl_history_seen"

func simklSeenMap(ctx context.Context, q database.Querier) map[string]string {
	m := map[string]string{}
	if v, _ := database.Setting(ctx, q, watchGroup, simklSeenKey); v != "" {
		_ = json.Unmarshal([]byte(v), &m)
	}
	return m
}

func putSimklSeen(tx *sql.Tx, m map[string]string) error {
	raw, _ := json.Marshal(m)
	return database.PutSetting(tx, watchGroup, simklSeenKey, string(raw), domain.System, time.Now().UTC())
}

// simklHistorySeen is the stamp of person's last kept Simkl read.
func simklHistorySeen(ctx context.Context, q database.Querier, person int64) string {
	return simklSeenMap(ctx, q)[strconv.FormatInt(person, 10)]
}

// replaceSimklWatchState swaps one person's Simkl rows for a whole pass and
// keeps stamp as what was read, unless the owner turned watch history off
// while it was read. Nobody else's rows change.
func replaceSimklWatchState(ctx context.Context, s *database.Store, userID int64, rows []watchRow, stamp string, at time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if !WatchHistoryOn(ctx, tx) {
			return nil
		}
		seen := simklSeenMap(ctx, tx)
		seen[strconv.FormatInt(userID, 10)] = stamp
		if err := putSimklSeen(tx, seen); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM simkl_watch_state WHERE user_id = ?", userID); err != nil {
			return err
		}
		st, err := tx.Prepare(`INSERT INTO simkl_watch_state(user_id, title_id, kind, season, episode, last_watched_at, read_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		defer st.Close()
		readAt := database.FormatTime(at)
		for _, r := range rows {
			var last any
			if r.last != nil {
				last = database.FormatTime(*r.last)
			}
			if _, err := st.Exec(userID, r.title, r.kind, r.season, r.episode, last, readAt); err != nil {
				return err
			}
		}
		return nil
	})
}

// clearSimklWatchState deletes one person's Simkl rows and what was read.
func clearSimklWatchState(ctx context.Context, s *database.Store, userID int64) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM simkl_watch_state WHERE user_id = ?", userID); err != nil {
			return err
		}
		seen := simklSeenMap(ctx, tx)
		delete(seen, strconv.FormatInt(userID, 10))
		return putSimklSeen(tx, seen)
	})
}

// keepSimklWatchState deletes the Simkl rows of everyone not in readers.
func keepSimklWatchState(ctx context.Context, s *database.Store, readers []int64) error {
	keep, _ := json.Marshal(readers)
	if readers == nil {
		keep = []byte("[]")
	}
	return s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM simkl_watch_state WHERE user_id NOT IN (SELECT value FROM json_each(?))", string(keep)); err != nil {
			return err
		}
		seen, kept := simklSeenMap(ctx, tx), map[string]string{}
		for _, r := range readers {
			if k := strconv.FormatInt(r, 10); seen[k] != "" {
				kept[k] = seen[k]
			}
		}
		if len(kept) == len(seen) {
			return nil
		}
		return putSimklSeen(tx, kept)
	})
}

// eachSimklWatchedBy calls fn for every movie (season and episode 0) and
// episode the person marked watched on Simkl.
func eachSimklWatchedBy(ctx context.Context, q database.Lister, userID int64, fn func(title int64, season, episode int)) error {
	rows, err := q.QueryContext(ctx, "SELECT title_id, season, episode FROM simkl_watch_state WHERE user_id = ?", userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var title int64
		var season, episode int
		if err := rows.Scan(&title, &season, &episode); err != nil {
			return err
		}
		fn(title, season, episode)
	}
	return rows.Err()
}
