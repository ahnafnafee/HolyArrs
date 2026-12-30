package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestHomeRevisionTracksCommittedChanges(t *testing.T) {
	s, err := Open(t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	write := func(sqlText string) {
		t.Helper()
		if err := s.WriteBookkeeping(t.Context(), func(tx *sql.Tx) error { _, err := tx.Exec(sqlText); return err }); err != nil {
			t.Fatal(err)
		}
	}
	write("CREATE TABLE home_test_input (id INTEGER PRIMARY KEY)")
	before := s.HomeTag()
	if before == "" {
		t.Fatal("missing initial revision")
	}
	const enqueue = `INSERT INTO jobs (created_at,created_by,updated_at,updated_by,kind,run_after,asked_by)
		VALUES ('2026-01-01','{}','2026-01-01','{}','fixture','2026-01-01','{}')`
	write(enqueue)
	if got := s.HomeTag(); got != before {
		t.Fatal("queue bookkeeping invalidated Home")
	}
	sentinel := errors.New("rollback")
	err = s.WriteBookkeeping(t.Context(), func(tx *sql.Tx) error {
		if _, err := tx.Exec("INSERT INTO home_test_input(id) VALUES(NULL)"); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) || s.HomeTag() != before {
		t.Fatalf("rollback changed revision: %v", err)
	}
	if err := s.Write(t.Context(), func(tx *sql.Tx) error { _, err := tx.Exec(enqueue); return err }); err != nil {
		t.Fatal(err)
	}
	if s.HomeTag() == before {
		t.Fatal("ordinary write should invalidate conservatively")
	}
	before = s.HomeTag()
	write(enqueue + "; INSERT INTO home_test_input(id) VALUES(NULL)")
	if s.HomeTag() == before {
		t.Fatal("mixed transaction did not invalidate Home")
	}
	write("CREATE TRIGGER home_test_job AFTER INSERT ON jobs BEGIN INSERT INTO home_test_input(id) VALUES(NULL); END")
	before = s.HomeTag()
	write(enqueue)
	if s.HomeTag() == before {
		t.Fatal("triggered changes did not invalidate Home")
	}
	before = s.HomeTag()
	mainBefore := s.MainTag()
	if err := s.WriteCore(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO known_places(user_key, ip_key, last_at) VALUES ('name:test', 'ip:203.0.113.1', '2026-01-01T00:00:00Z')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if s.MainTag() == mainBefore {
		t.Fatal("known_places write did not advance MainTag")
	}
	if got := s.HomeTag(); got != before {
		t.Fatalf("known_places write invalidated HomeTag: got %q, want %q", got, before)
	}
}

// LibraryTag moves on a commit that changes files, versions, slots, titles, items or parts,
// directly or through a trigger, and on no other.
func TestLibraryTagTracksLibraryTables(t *testing.T) {
	s, err := Open(t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	write := func(sqlText string) {
		t.Helper()
		if err := s.Write(t.Context(), func(tx *sql.Tx) error { _, err := tx.Exec(sqlText); return err }); err != nil {
			t.Fatal(err)
		}
	}
	write("CREATE TABLE library_test_input (id INTEGER PRIMARY KEY)")
	write("CREATE TABLE library_test_other (id INTEGER PRIMARY KEY)")
	before := s.LibraryTag()
	if before == "" {
		t.Fatal("missing initial revision")
	}
	write("INSERT INTO library_test_input(id) VALUES(NULL)")
	if s.LibraryTag() != before {
		t.Fatal("a write to another table moved LibraryTag")
	}
	homeBefore := s.HomeTag()
	write(`INSERT INTO jobs (created_at,created_by,updated_at,updated_by,kind,run_after,asked_by)
		VALUES ('2026-01-01','{}','2026-01-01','{}','fixture','2026-01-01','{}')`)
	if s.LibraryTag() != before || s.HomeTag() == homeBefore {
		t.Fatal("an ordinary write must still move HomeTag and leave LibraryTag")
	}
	write("UPDATE titles SET name = name")
	if s.LibraryTag() != before {
		t.Fatal("a write that changed no row moved LibraryTag")
	}
	write(`INSERT INTO titles (kind, name, sort_name, state, metadata_source, why_added, created_at, created_by, updated_at, updated_by)
		VALUES ('movie', 'A', 'a', 'active', 'local', 'by_hand', 'a', '{}', 'a', '{}')`)
	if got := s.LibraryTag(); got == before || got == "" {
		t.Fatal("a new title did not move LibraryTag")
	}
	before = s.LibraryTag()
	write(`INSERT INTO parts (title_id, kind, name, keep_up_to_date, source_ids, pressings, created_at, created_by, updated_at, updated_by)
		SELECT id, 'season', 'S', 1, '{}', '[]', 'a', '{}', 'a', '{}' FROM titles`)
	if s.LibraryTag() == before {
		t.Fatal("a new part did not move LibraryTag")
	}
	before = s.LibraryTag()
	write(`INSERT INTO items (title_id, kind, keep_up_to_date, source_ids, created_at, created_by, updated_at, updated_by)
		SELECT id, 'movie', 1, '{}', 'a', '{}', 'a', '{}' FROM titles`)
	if s.LibraryTag() == before {
		t.Fatal("a new item did not move LibraryTag")
	}
	write("CREATE TRIGGER library_test_title AFTER INSERT ON library_test_other BEGIN UPDATE titles SET name = 'B'; END")
	before = s.LibraryTag()
	write("INSERT INTO library_test_other(id) VALUES(NULL)")
	if s.LibraryTag() == before {
		t.Fatal("a triggered title change did not move LibraryTag")
	}
}

// A write that began before anyone read LibraryTag did not watch its rows, so
// it moves the tag: a reply kept under the tag read during it would otherwise
// outlive the change.
func TestLibraryTagMovesForAWriteItDidNotWatch(t *testing.T) {
	s, err := Open(t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	var during string
	if err := s.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO titles (kind, name, sort_name, state, metadata_source, why_added, created_at, created_by, updated_at, updated_by)
			VALUES ('movie', 'A', 'a', 'active', 'local', 'by_hand', 'a', '{}', 'a', '{}')`)
		during = s.LibraryTag()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if during == "" || s.LibraryTag() == during {
		t.Fatalf("a write begun before the first read left LibraryTag at %q", during)
	}
}

// A write on a connection that cannot watch rows still runs, and counts as
// changing every table, so both tags move.
func TestHomeWriteOnAnUnwatchableConnection(t *testing.T) {
	var w homeWrite
	tx, release, err := w.begin(t.Context(), sql.OpenDB(unwatchable{}))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if !w.other || !w.library {
		t.Fatalf("an unwatched write counts as %+v", w)
	}
}

// unwatchable is a database whose connections take no row hook.
type unwatchable struct{}

func (unwatchable) Connect(context.Context) (driver.Conn, error) { return unwatchable{}, nil }
func (unwatchable) Driver() driver.Driver                        { return nil }
func (unwatchable) Prepare(string) (driver.Stmt, error)          { return nil, errors.New("no statements") }
func (unwatchable) Close() error                                 { return nil }
func (unwatchable) Begin() (driver.Tx, error)                    { return unwatchable{}, nil }
func (unwatchable) Commit() error                                { return nil }
func (unwatchable) Rollback() error                              { return nil }

// A reader holding a rollback journal can delay Commit after the row changes
// have run. During that interval neither revision can safely be published.
func TestHomeRevisionDuringRollbackJournalCommit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tag   func(*Store) string
		write func(*Store, *testing.T) error
	}{
		{"HomeTag", (*Store).HomeTag, func(s *Store, t *testing.T) error {
			return s.WriteBookkeeping(t.Context(), func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE settings SET value=value WHERE rowid=(SELECT min(rowid) FROM settings)")
				return err
			})
		}},
		{"LibraryTag", (*Store).LibraryTag, func(s *Store, t *testing.T) error {
			return s.Write(t.Context(), func(tx *sql.Tx) error {
				_, err := tx.Exec(`INSERT INTO titles (kind, name, sort_name, state, metadata_source, why_added, created_at, created_by, updated_at, updated_by)
					VALUES ('movie', 'A', 'a', 'active', 'local', 'by_hand', 'a', '{}', 'a', '{}')`)
				return err
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := Open(t.TempDir(), unraidShare())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.Close() })
			before := tc.tag(s)
			read, err := s.Read().Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer read.Rollback()
			var n int
			if err := read.QueryRow("SELECT count(*) FROM settings").Scan(&n); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- tc.write(s, t) }()
			deadline := time.Now().Add(3 * time.Second)
			for tc.tag(s) != "" {
				select {
				case err := <-done:
					t.Fatalf("write did not wait for reader: %v", err)
				default:
				}
				if time.Now().After(deadline) {
					t.Fatal("revision remained cacheable while waiting for a commit")
				}
				time.Sleep(time.Millisecond)
			}
			if err := read.Rollback(); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if after := tc.tag(s); after == "" || after == before {
				t.Fatal("completed revision was not published")
			}
		})
	}
}

// BenchmarkHomeRevisionWrite compares the same writer workload before and after
// a Home client or Library Stats starts using a tag, including larger import
// transactions.
func BenchmarkHomeRevisionWrite(b *testing.B) {
	for _, rows := range []int{1, 1000} {
		for _, watch := range []string{"none", "home", "library"} {
			b.Run(fmt.Sprintf("rows=%d/watched=%s", rows, watch), func(b *testing.B) {
				s, err := Open(b.TempDir(), Options{})
				if err != nil {
					b.Fatal(err)
				}
				b.Cleanup(func() { s.Close() })
				write := func(q string, args ...any) {
					b.Helper()
					if err := s.Write(b.Context(), func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
						b.Fatal(err)
					}
				}
				write("CREATE TABLE bench_home (id INTEGER PRIMARY KEY, amount INTEGER)")
				write("WITH RECURSIVE seq(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM seq WHERE x<?) INSERT INTO bench_home SELECT x,0 FROM seq", rows)
				switch watch {
				case "home":
					s.HomeTag()
				case "library":
					s.LibraryTag()
				}
				b.ResetTimer()
				for b.Loop() {
					write("UPDATE bench_home SET amount=amount+1")
				}
			})
		}
	}
}

// BenchmarkHomeQueueWrite measures the bookkeeping transaction the row observer actually inspects.
func BenchmarkHomeQueueWrite(b *testing.B) {
	for _, active := range []bool{false, true} {
		b.Run(fmt.Sprintf("home_active=%t", active), func(b *testing.B) {
			s, err := Open(b.TempDir(), Options{})
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { s.Close() })
			if err := s.Write(b.Context(), func(tx *sql.Tx) error {
				_, err := tx.Exec(`INSERT INTO jobs(id,created_at,created_by,updated_at,updated_by,kind,run_after,asked_by) VALUES(1,'t','{}','t','{}','test','t','{}')`)
				return err
			}); err != nil {
				b.Fatal(err)
			}
			if active {
				s.HomeTag()
			}
			for b.Loop() {
				if err := s.WriteBookkeeping(b.Context(), func(tx *sql.Tx) error { _, err := tx.Exec("UPDATE jobs SET attempt=attempt+1 WHERE id=1"); return err }); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
