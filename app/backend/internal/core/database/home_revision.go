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

// HomeTag preserves the revision for observed queue or sign-in writes that
// changed only jobs, schedules or sessions. All other commits invalidate it.
// An empty tag means a relevant commit is in progress.
func (s *Store) HomeTag() string {
	if s == nil || s.main == nil {
		return ""
	}
	rev := &s.main.home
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

type homeWrite struct {
	ignored bool
	other   bool
}

func (w *homeWrite) record(change sqlite.SQLitePreUpdateData) {
	if w.other {
		return
	}
	if change.DatabaseName == "main" {
		switch change.TableName {
		case "jobs", "schedules", "sessions":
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
			if h, ok := raw.(sqlite.HookRegisterer); ok {
				h.RegisterPreUpdateHook(callback)
			}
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
