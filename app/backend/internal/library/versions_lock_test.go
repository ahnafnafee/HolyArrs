package library

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A rescan holds the file lock while it works; saving a Version touches
// no file or folder and must not wait for it (#1982).
func TestVersionEditDoesNotWaitForTheFileLock(t *testing.T) {
	dir := t.TempDir()
	s, err := database.Open(filepath.Join(dir, "db"), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	seedMoviesForRescanLockTest(t, s, filepath.Join(dir, "movies"), 1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var title, version int64
	if err := s.Read().QueryRowContext(ctx, "SELECT title_id, id FROM versions LIMIT 1").Scan(&title, &version); err != nil {
		t.Fatal(err)
	}
	defer s.LockFiles()()

	by := domain.Actor{Kind: "system"}
	keep := false
	if _, err := EditVersion(ctx, s, title, version, VersionChange{KeepUpToDate: &keep}, by); err != nil {
		t.Errorf("edit: %v", err)
	}
}

// A movie's details refresh only writes the database, so it does not wait
// for a rescan either (#1982: refresh_titles sat still for the whole rescan).
func TestRefreshDoesNotWaitForTheFileLock(t *testing.T) {
	s := open(t)
	p := addRefreshMovies(t, s, 1)
	svc := &Service{Store: s, Metadata: p, Now: func() time.Time { return now }}
	var id int64
	if err := s.Read().QueryRow("SELECT id FROM titles LIMIT 1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer s.LockFiles()()
	if _, err := svc.RefreshTitle(ctx, id, domain.System, nil); err != nil {
		t.Errorf("refresh: %v", err)
	}
}
