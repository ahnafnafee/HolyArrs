package database

import (
	"database/sql"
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
}

// A reader holding a rollback journal can delay Commit after the row changes
// have run. During that interval neither revision can safely be published.
func TestHomeRevisionDuringRollbackJournalCommit(t *testing.T) {
	s, err := Open(t.TempDir(), unraidShare())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	before := s.HomeTag()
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
	go func() {
		done <- s.WriteBookkeeping(t.Context(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE settings SET value=value WHERE rowid=(SELECT min(rowid) FROM settings)")
			return err
		})
	}()
	deadline := time.Now().Add(3 * time.Second)
	for s.HomeTag() != "" {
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
	if after := s.HomeTag(); after == "" || after == before {
		t.Fatal("completed revision was not published")
	}
}

// BenchmarkHomeRevisionWrite compares the same writer workload before and after
// a Home client starts using validators, including larger import transactions.
func BenchmarkHomeRevisionWrite(b *testing.B) {
	for _, rows := range []int{1, 1000} {
		for _, watch := range []bool{false, true} {
			b.Run(fmt.Sprintf("rows=%d/home_active=%t", rows, watch), func(b *testing.B) {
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
				if watch {
					s.HomeTag()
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
