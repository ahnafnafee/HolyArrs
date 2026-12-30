package metadata

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// simklPerson is one person's Simkl sign-in (simkl_people).
type simklPerson struct {
	access, refresh  string
	expires, problem string
	on               bool
	seen             map[string]string // what was last read whole, by key
}

// readSimklPerson reads person's row and opens their tokens.
func readSimklPerson(ctx context.Context, v *secrets.Vault, person int64) (simklPerson, error) {
	p := simklPerson{seen: map[string]string{}}
	var secret sql.NullInt64
	var seen string
	err := v.Store().Read().QueryRowContext(ctx, `SELECT tokens_secret, expires_at, history_on, problem, seen
		FROM simkl_people WHERE user_id = ?`, person).Scan(&secret, &p.expires, &p.on, &p.problem, &seen)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	_ = json.Unmarshal([]byte(seen), &p.seen)
	if secret.Valid && secret.Int64 > 0 {
		raw, err := v.Get(ctx, secret.Int64)
		if err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return p, err
		}
		var pair traktPair
		if raw != "" && json.Unmarshal([]byte(raw), &pair) == nil {
			p.access, p.refresh = pair.Access, pair.Refresh
		}
	}
	return p, nil
}

// saveSimklTokens keeps a person's new tokens and clears any problem. A
// first sign-in starts with history_on off; a later one keeps the choice.
func saveSimklTokens(ctx context.Context, v *secrets.Vault, person int64, pair traktPair, expires string, by database.Actor) error {
	raw, _ := json.Marshal(pair)
	return v.Store().Write(ctx, func(tx *sql.Tx) error {
		var old sql.NullInt64
		err := tx.QueryRowContext(ctx, "SELECT tokens_secret FROM simkl_people WHERE user_id = ?", person).Scan(&old)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		id, err := v.PutTx(tx, "simkl_tokens", string(raw), by)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO simkl_people(user_id, tokens_secret, expires_at, updated_at) VALUES (?, ?, ?, ?)
			ON CONFLICT(user_id) DO UPDATE SET tokens_secret = excluded.tokens_secret, expires_at = excluded.expires_at,
				problem = '', updated_at = excluded.updated_at`, person, id, expires, database.FormatTime(time.Now())); err != nil {
			return err
		}
		if old.Valid {
			return secrets.DeleteTx(ctx, tx, old.Int64)
		}
		return nil
	})
}

// endSimklPerson drops a person's tokens and what was read, and keeps why
// ("" for a sign-out). Their choice of history_on stays.
func endSimklPerson(ctx context.Context, v *secrets.Vault, person int64, problem string) error {
	return v.Store().Write(ctx, func(tx *sql.Tx) error {
		var old sql.NullInt64
		err := tx.QueryRowContext(ctx, "SELECT tokens_secret FROM simkl_people WHERE user_id = ?", person).Scan(&old)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE simkl_people SET tokens_secret = NULL, expires_at = '', problem = ?, seen = '{}', updated_at = ?
			WHERE user_id = ?`, problem, database.FormatTime(time.Now()), person); err != nil {
			return err
		}
		if old.Valid {
			return secrets.DeleteTx(ctx, tx, old.Int64)
		}
		return nil
	})
}

// setSimklOn saves a person's "Bring in what I watch elsewhere" switch.
func setSimklOn(ctx context.Context, s *database.Store, person int64, on bool) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO simkl_people(user_id, history_on, updated_at) VALUES (?, ?, ?)
			ON CONFLICT(user_id) DO UPDATE SET history_on = excluded.history_on, updated_at = excluded.updated_at`, person, on, database.FormatTime(time.Now()))
		return err
	})
}

// markSimklSeen keeps the text of each key in seen for person; nil drops the
// key. Someone who signed out since keeps nothing: a new sign-in starts over.
func markSimklSeen(ctx context.Context, s *database.Store, person int64, seen map[string]any) error {
	raw, err := json.Marshal(seen)
	if err != nil {
		return err
	}
	return s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE simkl_people SET seen = json_patch(seen, ?) WHERE user_id = ? AND tokens_secret IS NOT NULL", string(raw), person)
		return err
	})
}

// simklReaders lists the people signed in with Simkl who turned on "Bring
// in what I watch elsewhere".
func simklReaders(ctx context.Context, q database.Lister) ([]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT user_id FROM simkl_people WHERE history_on = 1 AND tokens_secret IS NOT NULL ORDER BY user_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
