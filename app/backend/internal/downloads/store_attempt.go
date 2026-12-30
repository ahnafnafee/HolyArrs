package downloads

import (
	"context"
	"database/sql"
	"time"
)

// resolveAttempt marks a pending Downloader attempt resolved. It returns
// ErrAttemptStopped when the attempt was no longer pending.
func (m *Manager) resolveAttempt(ctx context.Context, id int64) error {
	return m.Store.Write(ctx, func(tx *sql.Tx) error {
		return m.resolveAttemptTx(ctx, tx, id)
	})
}

func (m *Manager) resolveAttemptTx(ctx context.Context, tx *sql.Tx, id int64) error {
	res, e := tx.ExecContext(ctx, "UPDATE downloader_attempts SET state = 'resolved', updated_at = ? WHERE id = ? AND state = 'pending'", m.now().Format(time.RFC3339Nano), id)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e == nil && n != 1 {
		return ErrAttemptStopped
	}
	return e
}

// dueAttempts lists the Slot and Release of pending sends made at or before
// cutoff, those after record m.settleAfter first and then from the oldest, and
// moves it on: passes take turns, so stuck old sends never hide a newer one.
func (m *Manager) dueAttempts(ctx context.Context, cutoff string, limit int) ([][2]int64, error) {
	rows, err := m.Store.Read().QueryContext(ctx, `SELECT id, slot_id, release_id FROM downloader_attempts
		WHERE state = 'pending' AND created_at <= ? ORDER BY id <= ?, id LIMIT ?`, cutoff, m.settleAfter, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][2]int64
	for rows.Next() {
		var p [2]int64
		if err := rows.Scan(&m.settleAfter, &p[0], &p[1]); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// UnconfirmedSends counts, per Downloader, the pending sends made at or before
// cutoff. The times are compared here: RFC3339Nano text does not sort by time.
func UnconfirmedSends(ctx context.Context, db *sql.DB, cutoff time.Time) (map[int64]int, error) {
	rows, err := db.QueryContext(ctx, "SELECT downloader_id, created_at FROM downloader_attempts WHERE state = 'pending'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var created string
		if err := rows.Scan(&id, &created); err != nil {
			return nil, err
		}
		// A time that cannot be read counts as old, so the send still shows.
		if at, _ := time.Parse(time.RFC3339Nano, created); !at.After(cutoff) {
			out[id]++
		}
	}
	return out, rows.Err()
}
