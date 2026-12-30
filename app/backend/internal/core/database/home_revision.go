package database

import (
	"context"
	"database/sql"
	"fmt"
	"sync/atomic"

	"modernc.org/sqlite"
)

type homeRevision struct {
	observing atomic.Bool
	version   atomic.Uint64
}

// HomeTag preserves the revision for observed queue, sign-in or provider cache
// writes that changed only jobs, schedules, sessions, known_places or
// lookup_cache. All other commits invalidate it.
// An empty tag means a relevant commit is in progress.
func (s *Store) HomeTag() string {
	if s == nil || s.main == nil {
		return ""
	}
	return s.tag(&s.main.home)
}

// LibraryTag is a revision that moves only on commits that change files,
// versions, slots, titles, items or parts (or that run before anyone asked for
// it, or that rebuild a table). An empty tag means such a commit may be in progress.
func (s *Store) LibraryTag() string {
	if s == nil || s.main == nil {
		return ""
	}
	return s.tag(&s.main.library)
}

func (s *Store) tag(rev *homeRevision) string {
	rev.observing.Store(true)
	n := rev.version.Load()
	if n%2 != 0 {
		return ""
	}
	return fmt.Sprintf("%s-%d", s.boot, n)
}

// WriteBookkeeping uses the ordinary write lane. It checks which rows actually
// changed, so a queue transaction that also updates library data invalidates Home.
func (s *Store) WriteBookkeeping(ctx context.Context, fn func(*sql.Tx) error) error {
	return s.main.queueWrite(ctx, fn, writeBookkeeping)
}

// homeWrite is what one transaction changed, as HomeTag and LibraryTag see it.
type homeWrite struct {
	ignored bool
	other   bool
	library bool
}

func (w *homeWrite) record(change sqlite.SQLitePreUpdateData) {
	if w.library {
		return
	}
	if change.DatabaseName == "main" {
		switch change.TableName {
		case "files", "versions", "slots", "titles", "items", "parts":
			w.library, w.other = true, true
			return
		case "jobs", "schedules", "sessions", "known_places", "lookup_cache":
			w.ignored = true
			return
		}
	}
	w.other = true
}

// Attach to the physical connection used by this transaction. Trigger and
// foreign-key changes count too. Unregister before returning it to the pool.
func (w *homeWrite) begin(ctx context.Context, db *sql.DB) (*sql.Tx, func(), error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, nil, err
	}
	hook := func(callback sqlite.PreUpdateHookFn) error {
		return conn.Raw(func(raw any) error {
			h, ok := raw.(sqlite.HookRegisterer)
			if !ok {
				// Rows it cannot watch count as changed, so both tags move.
				w.other, w.library = true, true
				return nil
			}
			h.RegisterPreUpdateHook(callback)
			return nil
		})
	}
	if err = hook(w.record); err != nil {
		conn.Close()
		return nil, nil, err
	}
	release := func() { _ = hook(nil); _ = conn.Close() }
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		release()
		return nil, nil, err
	}
	return tx, release, nil
}
