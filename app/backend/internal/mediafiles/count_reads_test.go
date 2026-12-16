package mediafiles

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// readCounter is a read-only pool on a test store that counts the queries
// run through it, so a test can show a read does not grow with the library.
type readCounter struct {
	db *sql.DB
	n  *atomic.Int64
}

var (
	countDriverOnce sync.Once
	countedReads    atomic.Int64
)

func countingReads(t *testing.T, s *database.Store) readCounter {
	t.Helper()
	countDriverOnce.Do(func() {
		base, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		sql.Register("sqlite-count-mediafiles", countDriver{base.Driver(), &countedReads})
		_ = base.Close()
	})
	db, err := sql.Open("sqlite-count-mediafiles", "file:"+filepath.ToSlash(filepath.Join(s.Dir(), database.MainFile))+"?_pragma=query_only(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return readCounter{db, &countedReads}
}

// reads runs fn and returns how many queries it ran.
func (c readCounter) reads(fn func()) int64 {
	before := c.n.Load()
	fn()
	return c.n.Load() - before
}

type countDriver struct {
	driver.Driver
	n *atomic.Int64
}

func (d countDriver) Open(name string) (driver.Conn, error) {
	c, err := d.Driver.Open(name)
	if err != nil {
		return nil, err
	}
	return countConn{c, d.n}, nil
}

type countConn struct {
	driver.Conn
	n *atomic.Int64
}

func (c countConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	c.n.Add(1)
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, q, args)
}

func (c countConn) CheckNamedValue(v *driver.NamedValue) error {
	if ch, ok := c.Conn.(driver.NamedValueChecker); ok {
		return ch.CheckNamedValue(v)
	}
	return driver.ErrSkip
}
