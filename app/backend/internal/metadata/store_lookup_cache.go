package metadata

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// LookupCache keeps provider answers in the lookup_cache table with an
// expiry. It is not the person's data: rows may go at any
// time. It satisfies metadata.Cache.
type LookupCache struct{ Store *database.Store }

// Get returns the body cached under key when it has not expired at now.
func (c LookupCache) Get(ctx context.Context, key string, now time.Time) ([]byte, bool, error) {
	var body []byte
	err := c.Store.Reader(ctx).QueryRowContext(ctx, "SELECT body FROM lookup_cache WHERE key = ? AND expires_at > ?", key, database.FormatTime(now)).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return body, false, err
	}
	body, ok := unpack(body)
	return body, ok, nil
}

// GetMany returns the unexpired bodies cached under keys, in bounded chunks
// so a large Library list reads them in a few queries instead of one per title.
func (c LookupCache) GetMany(ctx context.Context, keys []string, now time.Time) (map[string][]byte, error) {
	out := make(map[string][]byte, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	ts := database.FormatTime(now)
	const chunk = 400
	for i := 0; i < len(keys); i += chunk {
		part := keys[i:min(i+chunk, len(keys))]
		args := make([]any, 0, len(part)+1)
		args = append(args, ts)
		var ph strings.Builder
		for j, k := range part {
			if j > 0 {
				ph.WriteByte(',')
			}
			ph.WriteByte('?')
			args = append(args, k)
		}
		rows, err := c.Store.Reader(ctx).QueryContext(ctx, "SELECT key, body FROM lookup_cache WHERE expires_at > ? AND key IN ("+ph.String()+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var k string
			var body []byte
			if err := rows.Scan(&k, &body); err != nil {
				_ = rows.Close()
				return nil, err
			}
			if body, ok := unpack(body); ok {
				out[k] = body
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}
	return out, nil
}

// Put stores body under key until expires, and drops a few expired rows so
// the table does not grow without end. Home does not show these rows, so the
// save keeps its revision.
func (c LookupCache) Put(ctx context.Context, key string, body []byte, now, expires time.Time) error {
	return c.Store.WriteBookkeeping(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO lookup_cache (key, body, fetched_at, expires_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (key) DO UPDATE SET body = excluded.body, fetched_at = excluded.fetched_at, expires_at = excluded.expires_at`,
			key, pack(body), database.FormatTime(now), database.FormatTime(expires)); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM lookup_cache WHERE key IN (SELECT key FROM lookup_cache WHERE expires_at <= ? LIMIT 100)", database.FormatTime(now))
		return err
	})
}

// trimBatch is how many rows one write of TrimKind removes.
const trimBatch = 50

const pastKeepSQL = "SELECT key, fetched_at FROM lookup_cache WHERE key >= ? AND key < ? ORDER BY fetched_at DESC LIMIT -1 OFFSET ?"

// TrimKind keeps the newest keep answers of one kind (the key up to its
// first "|") and drops the older ones. They are found on a read connection
// and go a few at a time, so saves and sign-ins never wait on it for long.
func (c LookupCache) TrimKind(ctx context.Context, kind string, keep int) error {
	// "}" is the character after "|", so the range is exactly this kind and
	// is read from the key's index.
	rows, err := c.Store.Read().QueryContext(ctx, pastKeepSQL, kind+"|", kind+"}", keep)
	if err != nil {
		return err
	}
	defer rows.Close()
	var old [][2]string
	for rows.Next() {
		var r [2]string
		if err := rows.Scan(&r[0], &r[1]); err != nil {
			return err
		}
		old = append(old, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for part := range slices.Chunk(old, trimBatch) {
		if err := c.Store.WriteBookkeeping(ctx, func(tx *sql.Tx) error {
			for _, r := range part {
				// An answer saved again since it was listed stays.
				if _, err := tx.Exec("DELETE FROM lookup_cache WHERE key = ? AND fetched_at = ?", r[0], r[1]); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
