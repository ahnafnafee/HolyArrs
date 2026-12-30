package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// Schedules lists every scheduled kind, by kind.
func Schedules(ctx context.Context, db *sql.DB) ([]Schedule, error) {
	return database.Select[Schedule](ctx, db, "schedules", "1 = 1 ORDER BY kind")
}

// lastFinishedSQL answers from the jobs_finished index.
const lastFinishedSQL = `SELECT started_at, ended_at FROM jobs WHERE kind = ? AND state IN ('done', 'failed', 'cancelled')
		ORDER BY id DESC LIMIT 1`

// LastFinished reads the start and end of a kind's newest finished Job, as
// the Schedules page reads it. Both are "" when it never ran.
func LastFinished(ctx context.Context, db *sql.DB, kind string) (started, ended string, err error) {
	var s, e sql.NullString
	err = db.QueryRowContext(ctx, lastFinishedSQL, kind).Scan(&s, &e)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	return s.String, e.String, err
}

// CountLive counts the Jobs in ids that are still queued or running.
func CountLive(ctx context.Context, db *sql.DB, ids []int64) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	var n int
	err := db.QueryRowContext(ctx, "SELECT count(*) FROM jobs WHERE state IN ('queued', 'running') AND id IN ("+
		strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+")", args...).Scan(&n)
	return n, err
}

// LiveJob is a queued or running Job as LiveOf reads it.
type LiveJob struct {
	DedupeKey string
	Params    map[string]any
}

// LiveOf lists the queued and running Jobs of kind.
func LiveOf(ctx context.Context, db *sql.DB, kind string) ([]LiveJob, error) {
	rows, err := db.QueryContext(ctx, "SELECT COALESCE(dedupe_key, ''), params FROM jobs WHERE kind = ? AND state IN ('queued', 'running')", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveJob
	for rows.Next() {
		var j LiveJob
		var params sql.NullString
		if err := rows.Scan(&j.DedupeKey, &params); err != nil {
			return nil, err
		}
		if params.Valid {
			_ = json.Unmarshal([]byte(params.String), &j.Params)
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// QueuedSlotSearches lists pending searches for clients waiting for a replacement.
func QueuedSlotSearches(ctx context.Context, db *sql.DB) ([]Job, error) {
	return database.Select[Job](ctx, db, "jobs", "state = 'queued' AND kind = ? ORDER BY id LIMIT 500", KindSearchSlot)
}
