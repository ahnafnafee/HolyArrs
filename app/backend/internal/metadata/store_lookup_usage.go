package metadata

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// CacheUse is what one kind of kept answer takes in lookup_cache; the kind
// is the key up to its first "|".
type CacheUse struct {
	Kind  string `json:"kind"`
	Rows  int64  `json:"rows"`
	Bytes int64  `json:"bytes"`
}

// clearBatch is how many rows one write removes, so the writer is never
// held for long.
const clearBatch = 1000

// lookupCacheUsageSQL works the sizes out first. Grouping the rows directly
// makes SQLite copy every kept answer into its sort, which took 20 seconds
// for 300 MB on a slow machine (#2397).
const lookupCacheUsageSQL = `WITH sizes AS MATERIALIZED (
		SELECT CASE WHEN instr(key,'|')>0 THEN substr(key,1,instr(key,'|')-1) ELSE 'other' END AS kind,
			length(body)+length(key) AS n FROM lookup_cache)
	SELECT kind, count(*), coalesce(sum(n),0) FROM sizes GROUP BY kind ORDER BY 3 DESC`

// Usage lists what each kind of kept answer takes (stored bytes).
func (c LookupCache) Usage(ctx context.Context) ([]CacheUse, error) {
	rows, err := c.Store.Read().QueryContext(ctx, lookupCacheUsageSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CacheUse
	for rows.Next() {
		var u CacheUse
		if err := rows.Scan(&u.Kind, &u.Rows, &u.Bytes); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Clear removes kept answers fetched since the given time (zero: all of
// them) and returns how many went. They are only copies of what outside
// services said, fetched again when a page needs them.
func (c LookupCache) Clear(ctx context.Context, since time.Time) (int64, error) {
	var total int64
	for {
		var n int64
		err := c.Store.Write(ctx, func(tx *sql.Tx) error {
			var res sql.Result
			var err error
			if since.IsZero() {
				res, err = tx.Exec("DELETE FROM lookup_cache WHERE key IN (SELECT key FROM lookup_cache LIMIT ?)", clearBatch)
			} else {
				res, err = tx.Exec("DELETE FROM lookup_cache WHERE key IN (SELECT key FROM lookup_cache WHERE fetched_at >= ? LIMIT ?)", database.FormatTime(since), clearBatch)
			}
			if err == nil {
				n, err = res.RowsAffected()
			}
			return err
		})
		total += n
		if err != nil || n < clearBatch {
			return total, err
		}
		if err := ctx.Err(); err != nil {
			return total, err
		}
	}
}

// CapTo drops the oldest answers until the table holds at most max stored
// bytes (down to 90% of it, so the next writes need no trim) and returns
// how many went. max <= 0 means no limit.
func (c LookupCache) CapTo(ctx context.Context, max int64) (int64, error) {
	if max <= 0 {
		return 0, nil
	}
	var total int64
	if err := c.Store.Read().QueryRowContext(ctx, "SELECT coalesce(sum(length(body)+length(key)),0) FROM lookup_cache").Scan(&total); err != nil || total <= max {
		return 0, err
	}
	excess := total - max + max/10
	// The oldest keys are read once and outside the single writer, so a large
	// cache never holds up other writes.
	rows, err := c.Store.Read().QueryContext(ctx, "SELECT key, length(body)+length(key) FROM lookup_cache ORDER BY fetched_at")
	if err != nil {
		return 0, err
	}
	var keys []string
	for rows.Next() && excess > 0 {
		var k string
		var sz int64
		if err := rows.Scan(&k, &sz); err != nil {
			_ = rows.Close()
			return 0, err
		}
		keys = append(keys, k)
		excess -= sz
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var removed int64
	for batch := range slices.Chunk(keys, clearBatch) {
		raw, err := json.Marshal(batch)
		if err != nil {
			return removed, err
		}
		if err := c.Store.WriteBookkeeping(ctx, func(tx *sql.Tx) error {
			res, err := tx.Exec("DELETE FROM lookup_cache WHERE key IN (SELECT value FROM json_each(?))", string(raw))
			if err == nil {
				n, _ := res.RowsAffected()
				removed += n
			}
			return err
		}); err != nil {
			return removed, err
		}
	}
	return removed, nil
}

// PackOld compresses up to limit rows that were stored before packing
// existed, and returns how many it packed (0: nothing is left to do).
func (c LookupCache) PackOld(ctx context.Context, limit int) (int, error) {
	type row struct {
		key, fetched string
		body         []byte
	}
	var todo []row
	rows, err := c.Store.Read().QueryContext(ctx, "SELECT key, fetched_at, body FROM lookup_cache WHERE length(body) >= ? AND substr(body,1,2) <> x'1f8b' LIMIT ?", packMin, limit)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.key, &r.fetched, &r.body); err != nil {
			_ = rows.Close()
			return 0, err
		}
		if p := pack(r.body); len(p) < len(r.body) {
			r.body = p
			todo = append(todo, r)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()
	if len(todo) == 0 {
		return 0, nil
	}
	var packed int64
	err = c.Store.Write(ctx, func(tx *sql.Tx) error {
		for _, r := range todo {
			// An answer saved again since it was read stays.
			res, err := tx.Exec("UPDATE lookup_cache SET body = ? WHERE key = ? AND fetched_at = ?", r.body, r.key, r.fetched)
			if err != nil {
				return err
			}
			n, _ := res.RowsAffected()
			packed += n
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return int(packed), nil
}

// PoolUsage is what the members' Explore suggestions take.
func (c LookupCache) PoolUsage(ctx context.Context) (rows, bytes int64, err error) {
	err = c.Store.Read().QueryRowContext(ctx, "SELECT count(*), coalesce(sum(length(pool)),0) FROM explore_pool").Scan(&rows, &bytes)
	return rows, bytes, err
}

// ClearPools removes the Explore suggestions built since the given time
// (zero: all); the daily job builds them again.
func (c LookupCache) ClearPools(ctx context.Context, since time.Time) (int64, error) {
	var n int64
	err := c.Store.Write(ctx, func(tx *sql.Tx) error {
		var res sql.Result
		var err error
		if since.IsZero() {
			res, err = tx.Exec("DELETE FROM explore_pool")
		} else {
			res, err = tx.Exec("DELETE FROM explore_pool WHERE built_at >= ?", database.FormatTime(since))
		}
		if err == nil {
			n, err = res.RowsAffected()
		}
		return err
	})
	return n, err
}
