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

// traktPerson is one person's Trakt sign-in (trakt_people).
type traktPerson struct {
	found            bool
	secret           int64 // the vault secret with both tokens; 0: none
	access, refresh  string
	username         string
	expires, problem string
	on               bool
}

// traktPair is what the tokens secret holds.
type traktPair struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
}

// readTraktPerson reads person's row and opens their tokens.
func readTraktPerson(ctx context.Context, v *secrets.Vault, person int64) (traktPerson, error) {
	var p traktPerson
	var secret sql.NullInt64
	err := v.Store().Read().QueryRowContext(ctx, `SELECT tokens_secret, username, expires_at, history_on, problem
		FROM trakt_people WHERE user_id = ?`, person).Scan(&secret, &p.username, &p.expires, &p.on, &p.problem)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.found = true
	if secret.Valid && secret.Int64 > 0 {
		p.secret = secret.Int64
		raw, err := v.Get(ctx, p.secret)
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

// saveTraktTokens keeps a person's new tokens (and, when name is not nil,
// their Trakt username), clearing any problem. A first sign-in starts with
// history_on as on says; a later one keeps the person's choice.
func saveTraktTokens(ctx context.Context, v *secrets.Vault, person int64, pair traktPair, expires string, name *string, on bool, by database.Actor) error {
	raw, _ := json.Marshal(pair)
	return v.Store().Write(ctx, func(tx *sql.Tx) error {
		var old sql.NullInt64
		err := tx.QueryRowContext(ctx, "SELECT tokens_secret FROM trakt_people WHERE user_id = ?", person).Scan(&old)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		id, err := v.PutTx(tx, "trakt_tokens", string(raw), by)
		if err != nil {
			return err
		}
		now := database.FormatTime(time.Now())
		if _, err := tx.ExecContext(ctx, `INSERT INTO trakt_people(user_id, tokens_secret, expires_at, history_on, problem, updated_at)
			VALUES (?, ?, ?, ?, '', ?)
			ON CONFLICT(user_id) DO UPDATE SET tokens_secret = excluded.tokens_secret, expires_at = excluded.expires_at,
				problem = '', updated_at = excluded.updated_at`, person, id, expires, on, now); err != nil {
			return err
		}
		if name != nil {
			if _, err := tx.ExecContext(ctx, "UPDATE trakt_people SET username = ? WHERE user_id = ?", *name, person); err != nil {
				return err
			}
		}
		if old.Valid {
			return secrets.DeleteTx(ctx, tx, old.Int64)
		}
		return nil
	})
}

// endTraktPerson drops a person's tokens and Trakt username and keeps why
// ("" for a sign-out). Their choice of history_on stays.
func endTraktPerson(ctx context.Context, v *secrets.Vault, person int64, problem string) error {
	return v.Store().Write(ctx, func(tx *sql.Tx) error {
		var old sql.NullInt64
		err := tx.QueryRowContext(ctx, "SELECT tokens_secret FROM trakt_people WHERE user_id = ?", person).Scan(&old)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE trakt_people SET tokens_secret = NULL, username = '', expires_at = '', problem = ?, updated_at = ?
			WHERE user_id = ?`, problem, database.FormatTime(time.Now()), person); err != nil {
			return err
		}
		if old.Valid {
			return secrets.DeleteTx(ctx, tx, old.Int64)
		}
		return nil
	})
}

// setTraktOn saves a person's "Bring in what I watch elsewhere" switch.
func setTraktOn(ctx context.Context, s *database.Store, person int64, on bool) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO trakt_people(user_id, history_on, updated_at) VALUES (?, ?, ?)
			ON CONFLICT(user_id) DO UPDATE SET history_on = excluded.history_on, updated_at = excluded.updated_at`,
			person, on, database.FormatTime(time.Now()))
		return err
	})
}

// traktReaders lists the people signed in with Trakt who turned on
// "Bring in what I watch elsewhere".
func traktReaders(ctx context.Context, q database.Lister) ([]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT user_id FROM trakt_people WHERE history_on = 1 AND tokens_secret IS NOT NULL ORDER BY user_id")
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

// errNoTraktOwner: there is no owner yet to give the old sign-in to; it is
// kept and moved later.
var errNoTraktOwner = errors.New("no owner to move the old Trakt sign-in to")

// moveOldTraktSignIn puts the one sign-in kept from before per-person sign-ins (in the Trakt
// settings group) into the owner's row with history_on set, so an
// upgrading owner sees no change.
func moveOldTraktSignIn(ctx context.Context, v *secrets.Vault, old map[string]string, owner int64) error {
	// The old sign-in was the server's, whoever made it: it always goes to
	// the owner, whose features (the Trakt tab, reviews) use it.
	if owner == 0 {
		return errNoTraktOwner
	}
	person := owner
	var have int
	_ = v.Store().Read().QueryRowContext(ctx, "SELECT count(*) FROM trakt_people WHERE user_id = ?", person).Scan(&have)
	if have > 0 {
		return nil
	}
	if old[traktAccessName] == "" && old[traktRefreshName] == "" {
		if old[traktProblemName] == "" {
			return nil
		}
		return v.Store().Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO trakt_people(user_id, history_on, problem, updated_at) VALUES (?, 1, ?, ?)`,
				person, old[traktProblemName], database.FormatTime(time.Now()))
			return err
		})
	}
	name := old[traktUserName]
	if err := saveTraktTokens(ctx, v, person, traktPair{Access: old[traktAccessName], Refresh: old[traktRefreshName]},
		old[traktExpiresName], &name, true, database.System); err != nil {
		return err
	}
	return nil
}
