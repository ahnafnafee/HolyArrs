package requests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// Statements of wetrakr.go and wetrakr_signin.go.
const (
	wtPersonSQL = `SELECT tokens_secret, username, expires_at, movies, shows, add_requested, stamp_movies, stamp_shows, checked_at, error
		FROM wetrakr_people WHERE user_id = ?`
	wtReadersSQL = `SELECT user_id FROM wetrakr_people
		WHERE tokens_secret IS NOT NULL AND (movies = 1 OR shows = 1) ORDER BY user_id`
	wtTokensSQL   = "SELECT tokens_secret FROM wetrakr_people WHERE user_id = ?"
	wtSaveSignSQL = `INSERT INTO wetrakr_people (user_id, tokens_secret, expires_at, error) VALUES (?, ?, ?, '')
		ON CONFLICT (user_id) DO UPDATE SET tokens_secret = excluded.tokens_secret, expires_at = excluded.expires_at, error = ''`
	wtSetNameSQL = "UPDATE wetrakr_people SET username = ? WHERE user_id = ?"
	wtEndSQL     = `UPDATE wetrakr_people SET tokens_secret = NULL, username = '', expires_at = '', stamp_movies = '', stamp_shows = '', error = ?
		WHERE user_id = ?`
	// A kind just turned on forgets its stamp, so the next check reads it.
	wtSwitchesSQL = `INSERT INTO wetrakr_people (user_id, movies, shows, add_requested) VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET movies = excluded.movies, shows = excluded.shows, add_requested = excluded.add_requested,
			stamp_movies = CASE WHEN wetrakr_people.movies = 0 THEN '' ELSE stamp_movies END,
			stamp_shows = CASE WHEN wetrakr_people.shows = 0 THEN '' ELSE stamp_shows END`
	wtCheckedSQL = "UPDATE wetrakr_people SET checked_at = ?, error = ? WHERE user_id = ?"
	wtStampsSQL  = "UPDATE wetrakr_people SET stamp_movies = ?, stamp_shows = ? WHERE user_id = ?"

	wtItemSQL     = "SELECT state, tries FROM wetrakr_items WHERE user_id = ? AND wetrakr_key = ?"
	wtSaveItemSQL = `INSERT INTO wetrakr_items (user_id, wetrakr_key, kind, name, year, state, ask_id, note, tries, seen_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, wetrakr_key) DO UPDATE SET name = excluded.name, year = excluded.year, state = excluded.state,
			ask_id = excluded.ask_id, note = excluded.note, tries = excluded.tries, seen_at = excluded.seen_at, updated_at = excluded.updated_at`
	wtRetrySQL = `SELECT count(*) FROM wetrakr_items WHERE user_id = ? AND kind = ?
		AND (state = ? OR (state = ? AND tries < ?)) AND updated_at < ?`
	wtDropWaitingSQL = `DELETE FROM wetrakr_items WHERE user_id = ? AND kind = ?
		AND (state = ? OR (state = ? AND tries < ?)) AND updated_at < ?`
	wtExpireSQL   = "UPDATE wetrakr_people SET expires_at = '' WHERE user_id = ?"
	wtFromListSQL = "SELECT count(*) FROM wetrakr_items WHERE user_id = ? AND ask_id = ?"
	wtStillSQL    = `SELECT count(*) FROM ask_people p JOIN asks a ON a.id = p.ask_id
		WHERE p.ask_id = ? AND p.user_id = ? AND a.state <> 'turned_down'`
	wtGoneSQL = `SELECT w.ask_id FROM wetrakr_added w WHERE w.user_id = ? AND w.ref IN (?, ?, ?)
		AND NOT EXISTS (SELECT 1 FROM ask_people p JOIN asks a ON a.id = p.ask_id
			WHERE p.ask_id = w.ask_id AND p.user_id = w.user_id AND a.state <> 'turned_down') LIMIT 1`
	wtItemsSQL = `SELECT name, year, kind, state, ask_id, note, seen_at, wetrakr_key FROM wetrakr_items
		WHERE user_id = ? ORDER BY updated_at DESC, seen_at DESC LIMIT ?`

	wtHaveSQL    = "SELECT ref, ids FROM wetrakr_added WHERE user_id = ? AND ask_id = ?"
	wtOthersSQL  = "SELECT count(*) FROM wetrakr_added WHERE user_id = ? AND ref = ? AND ask_id <> ?"
	wtAddSaveSQL = `INSERT INTO wetrakr_added (user_id, ask_id, ref, ids, added_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (user_id, ask_id) DO NOTHING`
	wtAddDeleteSQL = "DELETE FROM wetrakr_added WHERE user_id = ? AND ask_id = ?"
)

// wtExec runs one write statement.
func wtExec(ctx context.Context, s *database.Store, query string, args ...any) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, query, args...)
		return err
	})
}

// wetrakrPerson is one person's row (wetrakr_people).
type wetrakrPerson struct {
	secret                  int64 // the vault secret with both tokens; 0: not signed in
	username, expires       string
	movies, shows, add      bool
	stampMovies, stampShows string
	checkedAt               *time.Time
	problem                 string
}

// wetrakrTokens is what the tokens secret holds.
type wetrakrTokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
}

func readWetrakrPerson(ctx context.Context, db *sql.DB, userID int64) (wetrakrPerson, error) {
	var p wetrakrPerson
	var secret sql.NullInt64
	var at sql.NullString
	err := db.QueryRowContext(ctx, wtPersonSQL, userID).Scan(&secret, &p.username, &p.expires, &p.movies, &p.shows, &p.add,
		&p.stampMovies, &p.stampShows, &at, &p.problem)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.secret = secret.Int64
	if at.Valid {
		if t, err := time.Parse(database.TimeLayout, at.String); err == nil {
			p.checkedAt = &t
		}
	}
	return p, nil
}

// saveWetrakrTokens keeps a person's new tokens, replacing the old ones.
func saveWetrakrTokens(ctx context.Context, v *secrets.Vault, userID int64, tok wetrakrTokens, expires string, by database.Actor) error {
	raw, err := json.Marshal(tok)
	if err != nil {
		return err
	}
	return v.Store().Write(ctx, func(tx *sql.Tx) error {
		var old sql.NullInt64
		if err := tx.QueryRowContext(ctx, wtTokensSQL, userID).Scan(&old); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		id, err := v.PutTx(tx, "wetrakr_tokens", string(raw), by)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, wtSaveSignSQL, userID, id, expires); err != nil {
			return err
		}
		if old.Valid {
			return secrets.DeleteTx(ctx, tx, old.Int64)
		}
		return nil
	})
}

// endWetrakrSignIn drops a person's tokens and keeps why ("" for a
// sign-out). Their switches stay.
func endWetrakrSignIn(ctx context.Context, s *database.Store, userID int64, problem string) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		var old sql.NullInt64
		err := tx.QueryRowContext(ctx, wtTokensSQL, userID).Scan(&old)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, wtEndSQL, problem, userID); err != nil {
			return err
		}
		if old.Valid {
			return secrets.DeleteTx(ctx, tx, old.Int64)
		}
		return nil
	})
}

// readWetrakrItems reads the newest watchlist entries acted on.
func readWetrakrItems(ctx context.Context, db *sql.DB, userID int64) ([]WatchlistItem, error) {
	out := []WatchlistItem{}
	rows, err := db.QueryContext(ctx, wtItemsSQL, userID, WatchlistSize)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var it WatchlistItem
		var seen, key string
		if err := rows.Scan(&it.Name, &it.Year, &it.Kind, &it.State, &it.AskID, &it.Note, &seen, &key); err != nil {
			return out, err
		}
		it.SeenAt, _ = time.Parse(database.TimeLayout, seen)
		// WeTrakr's terms: a title shown from it links to its page there.
		if _, id, ok := strings.Cut(key, ":"); ok {
			it.URL = "https://wetrakr.com/" + it.Kind + "s/" + id
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
