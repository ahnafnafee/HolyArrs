package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// claimGated is claim while a part is off: it reads the next Jobs on the
// read pool (leaving out in SQL the kinds held whatever their subject),
// skips those the gate holds, page after page, and claims the first other
// one only if it is still queued and still not held.
func (q *Queue) claimGated(ctx context.Context, g Gate, kinds string, args []any) (Job, bool, error) {
	var j Job
	q.clearPreparedHeld(g)
	if ok, has := g.(OffKinds); has {
		if off := ok.OffKinds(); len(off) > 0 {
			kinds += " AND kind NOT IN (" + strings.TrimSuffix(strings.Repeat("?, ", len(off)), ", ") + ")"
			args = append([]any(nil), args...)
			for _, k := range off {
				args = append(args, k)
			}
		}
	}
	now := database.FormatTime(time.Now())
	for _, prio := range claimPriorities {
		afterCursor := false
		var lastRunAfter string
		var lastID int64
		for {
			c, nextRunAfter, nextID, more, err := q.gatedPage(ctx, g, prio, now, kinds, args, afterCursor, lastRunAfter, lastID)
			if err != nil {
				return j, false, err
			}
			if c != nil {
				return q.claimHeldCheck(ctx, g, *c)
			}
			if !more {
				break
			}
			afterCursor = true
			lastRunAfter = nextRunAfter
			lastID = nextID
		}
	}
	return j, false, nil
}

// gatedPage reads one page of queued Jobs for a single priority and returns
// the first the gate does not hold; more says a further page may hold one.
func (q *Queue) gatedPage(ctx context.Context, g Gate, prio, now, kinds string, args []any, afterCursor bool, lastRunAfter string, lastID int64) (*gatedCand, string, int64, bool, error) {
	db := q.s.Read()
	qArgs := make([]any, 0, 6+len(args))
	if afterCursor {
		qArgs = append(qArgs, prio, lastRunAfter, now, lastRunAfter, lastID)
	} else {
		qArgs = append(qArgs, prio, now)
	}
	qArgs = append(qArgs, args...)
	qArgs = append(qArgs, claimPage)
	rows, err := db.QueryContext(ctx, gatedPageSQL(kinds, afterCursor), qArgs...)
	if err != nil {
		return nil, "", 0, false, err
	}
	type cand = gatedCand
	var cs []cand
	var tailRunAfter string
	var tailID int64
	for rows.Next() {
		var c cand
		var subj sql.NullString
		var runAfter string
		if err := rows.Scan(&c.id, &c.kind, &subj, &runAfter); err != nil {
			rows.Close()
			return nil, "", 0, false, err
		}
		if subj.Valid && subj.String != "" && subj.String != "null" {
			c.subject = &database.Subject{}
			if json.Unmarshal([]byte(subj.String), c.subject) != nil {
				c.subject = nil
			}
		}
		tailRunAfter = runAfter
		tailID = c.id
		cs = append(cs, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, "", 0, false, err
	}
	for _, c := range cs {
		if !g.Held(ctx, db, c.kind, c.subject) {
			return &c, tailRunAfter, tailID, false, nil
		}
	}
	return nil, tailRunAfter, tailID, len(cs) == claimPage, nil
}

// claimHeldCheck claims c if it is still queued and, checked again inside
// the write, still not held (a part may have been turned off meanwhile).
func (q *Queue) claimHeldCheck(ctx context.Context, g Gate, c gatedCand) (Job, bool, error) {
	var j Job
	id := c.id
	found := false
	err := q.s.WriteBookkeeping(ctx, func(tx *sql.Tx) error {
		if g.Held(ctx, tx, c.kind, c.subject) {
			return nil // turned off meanwhile: it waits
		}
		now := database.FormatTime(time.Now())
		res, err := tx.Exec("UPDATE jobs SET state = 'running', attempt = attempt + 1, started_at = ?, updated_at = ? WHERE id = ? AND state = 'queued'", now, now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil // another worker took it
		}
		found = true
		return database.Get(ctx, tx, "jobs", id, &j)
	})
	if found && err == nil {
		q.notify(j)
	}
	return j, found && err == nil, err
}
