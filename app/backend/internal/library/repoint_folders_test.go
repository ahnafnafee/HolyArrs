package library

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A big Library is rechecked with each folder listed once, not once per
// title, and the changes land in short writes (#1880).
func TestRepointListsEachFolderOnce(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	const n = 450 // more than two write batches
	ids := make([]int64, n)
	for i := range ids {
		m := metadata.Movie{Name: fmt.Sprintf("Lab Movie %d", i), Year: 2001, IDs: map[string]string{"tmdb": fmt.Sprint(100000 + i)}}
		id, err := AddMovie(ctx, s, m, AddOptions{}, nil, now, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = id
	}
	for i := 0; i < 50; i++ { // folders already on disk, unrelated
		os.MkdirAll(filepath.Join(lf.Path, fmt.Sprintf("Other %d", i)), 0o755)
	}
	var kept string // a folder that exists keeps its name
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", ids[0]).Scan(&kept)
	os.MkdirAll(filepath.Join(lf.Path, kept), 0o755)

	var lists atomic.Int64
	readDir = func(d string) ([]os.DirEntry, error) { lists.Add(1); return os.ReadDir(d) }
	t.Cleanup(func() { readDir = os.ReadDir })

	ns, _ := mediafiles.ReadNaming(ctx, s.Read())
	ns.FolderPattern = "{title} - {year}"
	if err := mediafiles.PutNamingSettings(ctx, s, ns, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := RepointMissingFolders(ctx, s, ns, mediafiles.NamingGen()); err != nil {
		t.Fatal(err)
	}
	if got := lists.Load(); got != 1 {
		t.Fatalf("Library folder listed %d times, want 1", got)
	}
	var got string
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", ids[0]).Scan(&got)
	if got != kept {
		t.Fatalf("existing folder renamed: %q -> %q", kept, got)
	}
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", ids[n-1]).Scan(&got)
	if want := fmt.Sprintf("Lab Movie %d - 2001", n-1); got != want {
		t.Fatalf("last title: %q, want %q", got, want)
	}
}

// A newer naming save stops an older recheck before it writes (#1880).
func TestRepointStopsAfterNewerSave(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	addFolder(t, s)
	id, err := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var old, got string
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&old)
	ns, _ := mediafiles.ReadNaming(ctx, s.Read())
	ns.FolderPattern = "{title} - {year}"
	gen := mediafiles.NamingGen()
	if err := mediafiles.PutNamingSettings(ctx, s, ns, domain.System); err != nil { // the newer save
		t.Fatal(err)
	}
	if err := RepointMissingFolders(ctx, s, ns, gen); err != nil {
		t.Fatal(err)
	}
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&got)
	if got != old {
		t.Fatalf("stale recheck wrote: %q -> %q", old, got)
	}
}

// A stored folder that cannot be checked (not "missing", just unreadable)
// is left alone; only a folder that is really absent follows the pattern.
func TestRepointLeavesUncheckablePath(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	lf := addFolder(t, s)
	id, err := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	bad := "x\x00y" // stat fails with an error that is not "does not exist"
	s.Write(ctx, func(tx *sql.Tx) error { return mediafiles.SetVersionFolderName(ctx, tx, id, bad) })
	if _, err := os.Stat(filepath.Join(lf.Path, bad)); err == nil || os.IsNotExist(err) {
		t.Skipf("this system reports %v for the odd name", err)
	}
	ns, _ := mediafiles.ReadNaming(ctx, s.Read())
	ns.FolderPattern = "{title} - {year}"
	if err := RepointMissingFolders(ctx, s, ns, 0); err != nil {
		t.Fatal(err)
	}
	var got string
	s.Read().QueryRow("SELECT folder_name FROM versions WHERE title_id = ?", id).Scan(&got)
	if got != bad {
		t.Fatalf("uncheckable folder re-pointed to %q", got)
	}
}
