package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestRemoveByHandWithFileGone(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	id, err := AddMovie(ctx, s, dune, AddOptions{LibraryFolderID: lf.ID, MoreVersions: []VersionInput{{Label: "4K", LibraryFolderID: lf.ID}, {Label: "FR", LibraryFolderID: lf.ID}}}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	vs := versionsOf(t, s, id)
	file := func(version int64, rel, state string) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, version_id, relative_path, added_at, origin, placed_by, state)
				VALUES ('2026-01-01T00:00:00Z', 'system', '2026-01-01T00:00:00Z', 'system', ?, ?, '2026-01-01T00:00:00Z', 'imported', 'move', ?)`, version, rel, state)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	file(vs[0].ID, "Dune/main.mkv", "missing")
	file(vs[2].ID, "Dune FR/fr.mkv", "present")
	// An empty Library folder may be a drive that is not mounted.
	if err := RemoveVersionByHand(ctx, s, id, vs[0].ID, domain.System); !errors.Is(err, ErrFolderUnread) {
		t.Fatalf("empty folder: %v", err)
	}
	main := filepath.Join(lf.Path, "Dune", "main.mkv")
	if err := os.MkdirAll(filepath.Dir(main), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(main, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveVersionByHand(ctx, s, id, vs[0].ID, domain.System); !errors.Is(err, ErrFileBack) {
		t.Fatalf("file back on disk: %v", err)
	}
	if err := os.Remove(main); err != nil {
		t.Fatal(err)
	}
	// A move from another app never drops a missing file's record.
	if err := RemoveVersion(ctx, s, id, vs[0].ID, domain.System); !errors.Is(err, ErrMainVersion) {
		t.Fatalf("strict remove: %v", err)
	}
	if err := RemoveVersionByHand(ctx, s, id, vs[0].ID, domain.System); err != nil {
		t.Fatal(err)
	}
	// The Version with a file becomes Main, ahead of an older one without.
	got := versionsOf(t, s, id)
	if len(got) != 2 {
		t.Fatalf("versions %+v", got)
	}
	for _, v := range got {
		if v.IsMain != (v.ID == vs[2].ID) {
			t.Fatalf("main is %+v", got)
		}
	}
	// A Version that is not Main, with its file gone, goes the same way.
	file(vs[1].ID, "Dune 4K/4k.mkv", "missing")
	if err := RemoveVersionByHand(ctx, s, id, vs[1].ID, domain.System); err != nil {
		t.Fatal(err)
	}
	// Every missing file is checked, not only the first ones.
	for i := 0; i < 250; i++ {
		file(vs[2].ID, fmt.Sprintf("Dune FR/extra%03d.mkv", i), "missing")
	}
	back := filepath.Join(lf.Path, "Dune FR", "extra249.mkv")
	if err := os.MkdirAll(filepath.Dir(back), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(back, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE versions SET is_main = 0 WHERE id = ?", vs[2].ID)
		if err == nil {
			_, err = tx.Exec("UPDATE files SET state = 'gone' WHERE version_id = ? AND state = 'present'", vs[2].ID)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := RemoveVersionByHand(ctx, s, id, vs[2].ID, domain.System); !errors.Is(err, ErrFileBack) {
		t.Fatalf("251st file back: %v", err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE versions SET is_main = 1 WHERE id = ?", vs[2].ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(back); err != nil {
		t.Fatal(err)
	}
	// The last Version stays.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET state = 'missing' WHERE version_id = ?", vs[2].ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := RemoveVersionByHand(ctx, s, id, vs[2].ID, domain.System); !errors.Is(err, ErrMainVersion) {
		t.Fatalf("only Version: %v", err)
	}
}

// A Main with no file goes, whether or not another Version holds one yet; the
// one with a file takes over.
func TestRemoveByHandEmptyMain(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	id, err := AddMovie(ctx, s, dune, AddOptions{LibraryFolderID: lf.ID, MoreVersions: []VersionInput{{Label: "4K", LibraryFolderID: lf.ID}, {Label: "FR", LibraryFolderID: lf.ID}}}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	vs := versionsOf(t, s, id)
	file := func(version int64, rel, state string) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, version_id, relative_path, added_at, origin, placed_by, state)
				VALUES ('2026-01-01T00:00:00Z', 'system', '2026-01-01T00:00:00Z', 'system', ?, ?, '2026-01-01T00:00:00Z', 'imported', 'move', ?)`, version, rel, state)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	// While no other Version holds a file present, the oldest would take over.
	file(vs[1].ID, "Dune 4K/4k.mkv", "missing")
	if next, err := MainHandover(ctx, s.Read(), id); err != nil || next != vs[1].ID {
		t.Fatalf("no file present elsewhere: %d %v", next, err)
	}
	file(vs[2].ID, "Dune FR/fr.mkv", "present")
	// A move from another app keeps Main.
	if err := RemoveVersion(ctx, s, id, vs[0].ID, domain.System); !errors.Is(err, ErrMainVersion) {
		t.Fatalf("strict remove: %v", err)
	}
	if err := RemoveVersionByHand(ctx, s, id, vs[0].ID, domain.System); err != nil {
		t.Fatal(err)
	}
	got := versionsOf(t, s, id)
	if len(got) != 2 {
		t.Fatalf("versions %+v", got)
	}
	for _, v := range got {
		if v.IsMain != (v.ID == vs[2].ID) {
			t.Fatalf("main is %+v", got)
		}
	}
	// Records of deleted files hold nothing, except an old copy that could not
	// be put back and still waits.
	file(vs[2].ID, ".holyarrs-replaced/2026-01-01/Dune FR/old.mkv", "replaced")
	set := func(change string) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE files SET "+change+" WHERE version_id = ?", vs[2].ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	set("state = 'gone', hold_unresolved = 1")
	if err := RemoveVersionByHand(ctx, s, id, vs[2].ID, domain.System); !errors.Is(err, ErrVersionHasFiles) {
		t.Fatalf("an old copy not put back: %v", err)
	}
	set("relative_path = 'gone-for-good/' || id")
	if err := RemoveVersionByHand(ctx, s, id, vs[2].ID, domain.System); err != nil {
		t.Fatalf("main with old records only: %v", err)
	}
	// Its file is only missing: the last Version left still stays.
	if err := RemoveVersionByHand(ctx, s, id, vs[1].ID, domain.System); !errors.Is(err, ErrMainVersion) {
		t.Fatalf("only Version: %v", err)
	}
}
