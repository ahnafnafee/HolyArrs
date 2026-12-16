package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"
)

// #1852, rollback journal (Unraid share): writes commit while a backup copies,
// the copy still finishes under steady writes, and it holds every row it saw.
func TestSteppedSnapshotLetsWritesThrough(t *testing.T) {
	oldPages, oldPause := stepPages, stepPause
	stepPages, stepPause = 1, 5*time.Millisecond
	t.Cleanup(func() { stepPages, stepPause = oldPages, oldPause })

	s, err := Open(t.TempDir(), unraidShare())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	big := strings.Repeat("x", 4000)
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("CREATE TABLE fill(v TEXT)"); err != nil {
			return err
		}
		for i := 0; i < 400; i++ { // ~400 pages: hundreds of steps
			if _, err := tx.Exec("INSERT INTO fill VALUES(?)", big); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// A write in the middle of the copy, while the copy is part way.
	midWrite := make(chan error, 1)
	betweenSteps = func() {
		betweenSteps = nil
		wctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		midWrite <- s.Write(wctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("INSERT INTO fill VALUES('mid')")
			return err
		})
	}
	t.Cleanup(func() { betweenSteps = nil })

	out := t.TempDir()
	done := make(chan error, 1)
	go func() { _, _, err := s.Snapshot(out); done <- err }()

	wrote := 0
	for running := true; running; {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			running = false
		default:
			wctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			err := s.Write(wctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("INSERT INTO fill VALUES(?)", fmt.Sprint(wrote))
				return err
			})
			cancel()
			if err != nil {
				t.Fatalf("write %d during the backup: %v", wrote, err)
			}
			wrote++
			time.Sleep(2 * time.Millisecond)
		}
	}
	select {
	case err := <-midWrite:
		if err != nil {
			t.Fatalf("write in the middle of the backup: %v", err)
		}
	default:
		t.Fatal("the backup copied in one pass; no write could get in")
	}
	if wrote < 3 {
		t.Fatalf("only %d writes went through during the backup", wrote)
	}
	db, err := sql.Open("sqlite", fileURI(out+"/"+MainFile)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var ok string
	var n int
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&ok); err != nil || ok != "ok" {
		t.Fatalf("copy integrity %q %v", ok, err)
	}
	if err := db.QueryRow("SELECT count(*) FROM fill").Scan(&n); err != nil || n < 400 {
		t.Fatalf("copy rows %d %v", n, err)
	}
	t.Logf("%d writes during the backup, copy has %d rows", wrote, n)
}
