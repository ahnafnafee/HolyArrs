package database

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// The mark is in both databases, survives each way a copy is made, and is new
// each time.
func TestMarkWork(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	seen := map[uint32]bool{0: true}
	for range 3 {
		if err := s.MarkWork(context.Background()); err != nil {
			t.Fatal(err)
		}
		copies := t.TempDir()
		if _, _, err := s.Snapshot(copies); err != nil { // VACUUM INTO
			t.Fatal(err)
		}
		stepped := filepath.Join(copies, "stepped.db")
		if err := steppedCopy(s.main.db, stepped, -1); err != nil {
			t.Fatal(err)
		}
		want, err := WorkMark(filepath.Join(dir, MainFile)) // from the WAL
		if err != nil || seen[want] {
			t.Fatalf("mark %d %v, seen %v", want, err, seen)
		}
		seen[want] = true
		for _, p := range []string{filepath.Join(dir, EventsFile), filepath.Join(copies, MainFile), filepath.Join(copies, EventsFile), stepped} {
			if got, err := WorkMark(p); err != nil || got != want {
				t.Fatalf("%s: %d %v, want %d", p, got, err, want)
			}
		}
		for _, p := range []string{filepath.Join(copies, MainFile), stepped} {
			b, _ := os.ReadFile(p)
			if got := MarkIn(b); got != want {
				t.Fatalf("%s header: %d, want %d", p, got, want)
			}
		}
	}
	if MarkIn([]byte("short")) != 0 {
		t.Fatal("a short header has no mark")
	}
}
