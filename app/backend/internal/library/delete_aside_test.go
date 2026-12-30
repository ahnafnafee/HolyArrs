package library

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// asideWorld is deleteWorld after an import was cut off: the movie's copy
// waits in the holding folder, and its row still names its old place.
func asideWorld(t *testing.T, suffix string) (*Service, *database.Store, mediafiles.LibraryFolder, int64, mediafiles.File, string) {
	t.Helper()
	svc, s, lf, id, fs := deleteWorld(t)
	f := fs[0]
	setFile(t, s, f.ID, "UPDATE files SET size = ? WHERE id = ?", len("video:"+f.RelativePath))
	held := importer.HoldingDir + "/" + svc.now().Format("2006-01-02") + "/" + f.RelativePath + suffix
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(held)), "video:"+f.RelativePath)
	if err := os.Remove(filepath.Join(lf.Path, filepath.FromSlash(f.RelativePath))); err != nil {
		t.Fatal(err)
	}
	return svc, s, lf, id, f, held
}

func recentlyDeleted(t *testing.T, svc *Service, titleID int64) map[int64]bool {
	t.Helper()
	hs, err := svc.HeldFiles(context.Background(), titleID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[int64]bool{}
	for _, h := range hs {
		out[h.ID] = true
	}
	return out
}

// A movie removed with its files kept keeps the copy a cut-off import moved
// aside too: it is back at its place before the Library lets go of it.
func TestRemovePutsBackACopySetAside(t *testing.T) {
	for _, suffix := range []string{"", ".1"} {
		svc, s, lf, id, f, held := asideWorld(t, suffix)
		if _, err := svc.Remove(context.Background(), id, RemoveChoice{}, true, domain.System); err != nil {
			t.Fatal(err)
		}
		if diskText(lf, f.RelativePath) != "video:"+f.RelativePath || onDisk(lf, held) {
			t.Fatalf("%q: at its place %q, still held %v", suffix, diskText(lf, f.RelativePath), onDisk(lf, held))
		}
		if r := fileRow(t, s, f.ID); r.State != "present" || r.RelativePath != f.RelativePath {
			t.Fatalf("row %s %s", r.State, r.RelativePath)
		}
	}
}

// Its place is taken by another file: the old copy stays
// where it is, Recently deleted lists it, and the clean-up keeps it.
func TestRemoveListsACopyItCannotPutBack(t *testing.T) {
	svc, s, lf, id, f, held := asideWorld(t, "")
	ctx := context.Background()
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(f.RelativePath)), "the new copy")
	if _, err := svc.Remove(ctx, id, RemoveChoice{}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	if diskText(lf, f.RelativePath) != "the new copy" || !onDisk(lf, held) {
		t.Fatalf("at its place %q, held %v", diskText(lf, f.RelativePath), onDisk(lf, held))
	}
	if r := fileRow(t, s, f.ID); r.State != "replaced" || r.RelativePath != held {
		t.Fatalf("row %s %s", r.State, r.RelativePath)
	}
	if !recentlyDeleted(t, svc, id)[f.ID] {
		t.Fatal("Recently deleted does not list it")
	}
	svc.Now = func() time.Time { return now.AddDate(1, 0, 0) }
	if _, err := svc.CleanHolding(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	if !onDisk(lf, held) {
		t.Fatal("the clean-up deleted it")
	}
}

// Deleting the files too takes the copy the usual way, so it can be restored.
func TestRemoveWithFilesTakesACopySetAside(t *testing.T) {
	svc, s, lf, id, f, _ := asideWorld(t, "")
	p, err := svc.Remove(context.Background(), id, RemoveChoice{DeleteFiles: true}, true, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if onDisk(lf, f.RelativePath) || len(p.Held) != 2 || !recentlyDeleted(t, svc, id)[f.ID] {
		t.Fatalf("still in place %v, plan %+v", onDisk(lf, f.RelativePath), p.Held)
	}
	if r := fileRow(t, s, f.ID); r.State != "gone" || !onDisk(lf, r.RelativePath) {
		t.Fatalf("row %s %s", r.State, r.RelativePath)
	}
}

// Nothing moves while a removal is only looked at, nor for a copy the Library
// does not miss: one a row names, or one that another copy took over from.
func TestRemoveLeavesOtherHeldCopies(t *testing.T) {
	for _, name := range []string{"only the plan", "a row names it", "another copy fills its Slot"} {
		t.Run(name, func(t *testing.T) {
			svc, s, lf, id, f, held := asideWorld(t, "")
			switch name {
			case "a row names it":
				setFile(t, s, f.ID+2, "UPDATE files SET state = 'replaced', relative_path = ? WHERE id = ?", held)
			case "another copy fills its Slot":
				setFile(t, s, f.ID, "UPDATE slots SET file_id = (SELECT max(id) FROM files) WHERE id IN (SELECT j.value FROM files f, json_each(f.slot_ids) j WHERE f.id = ?)")
			}
			if _, err := svc.Remove(context.Background(), id, RemoveChoice{}, name != "only the plan", domain.System); err != nil {
				t.Fatal(err)
			}
			if onDisk(lf, f.RelativePath) || !onDisk(lf, held) {
				t.Fatalf("at its place %v, held %v", onDisk(lf, f.RelativePath), onDisk(lf, held))
			}
		})
	}
}

// Removing one Version drops its rows, so it stops when its copy comes back:
// the Version has a file again.
func TestRemoveVersionPutsBackACopySetAside(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	id, err := AddMovie(ctx, s, dune, AddOptions{LibraryFolderID: lf.ID, MoreVersions: []VersionInput{{Label: "4K", LibraryFolderID: lf.ID}}}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	v := versionsOf(t, s, id)[1]
	const rel = "Dune 4K/dune.mkv"
	f := mediafiles.File{SlotIDs: []int64{}, VersionID: v.ID, RelativePath: rel, Size: 5, AddedAt: now, Languages: []string{},
		MediaInfo: map[string]any{}, Origin: "imported", PlacedBy: "move", Role: "main", State: "missing"}
	if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := database.Insert(tx, "files", &f, domain.System); return err }); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(lf.Path, importer.HoldingDir, "2026-01-02", filepath.FromSlash(rel)), "video")
	// Its folder is gone, so the copy can't go back: the person is asked first.
	var waits *HeldFilesError
	if err := RemoveVersionAsked(ctx, s, id, v.ID, false, domain.System); !errors.As(err, &waits) || waits.N != 1 {
		t.Fatalf("its folder is gone: %v", err)
	}
	if !recentlyDeleted(t, &Service{Store: s, Now: func() time.Time { return now }}, id)[f.ID] {
		t.Fatal("Recently deleted does not list it")
	}
	setFile(t, s, f.ID, "UPDATE files SET state = 'missing', hold_unresolved = 0, relative_path = ? WHERE id = ?", rel)
	if err := os.MkdirAll(filepath.Join(lf.Path, "Dune 4K"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := RemoveVersionAsked(ctx, s, id, v.ID, false, domain.System); !errors.Is(err, ErrVersionHasFiles) {
		t.Fatalf("remove: %v", err)
	}
	if r := fileRow(t, s, f.ID); diskText(lf, rel) != "video" || r.State != "present" {
		t.Fatalf("at its place %q, row %s", diskText(lf, rel), r.State)
	}
}

// A folder in the holding folder that can't be read never stops a title from
// being removed: the clean-up leaves such a day alone and looks again.
func TestRemoveWithAHoldingFolderNobodyCanRead(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs folder rights")
	}
	svc, s, lf, id, f, held := asideWorld(t, "")
	ctx := context.Background()
	dir := filepath.Dir(filepath.Join(lf.Path, filepath.FromSlash(held)))
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := svc.Remove(ctx, id, RemoveChoice{}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	svc.Now = time.Now // the day it waits in is old enough by now
	if _, err := svc.CleanHolding(ctx, domain.System); err != nil {
		t.Logf("clean-up: %v", err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CleanHolding(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	if r := fileRow(t, s, f.ID); !onDisk(lf, held) || r.State != "replaced" {
		t.Fatalf("held %v, row %s %s", onDisk(lf, held), r.State, r.RelativePath)
	}
}

// Two imports were cut off on different days. The newest copy is the one kept,
// not the first the clean-up comes to.
func TestCleanHoldingListsTheNewestCopySetAside(t *testing.T) {
	svc, s, lf, id, f, held := asideWorld(t, "")
	older := filepath.Join(lf.Path, importer.HoldingDir, "2020-01-02", filepath.FromSlash(f.RelativePath))
	writeFile(t, older, "an older copy")
	setFile(t, s, id, "UPDATE titles SET state = 'removed' WHERE id = ?")
	svc.Now = time.Now
	for range 2 {
		if _, err := svc.CleanHolding(context.Background(), domain.System); err != nil {
			t.Fatal(err)
		}
	}
	if r := fileRow(t, s, f.ID); r.RelativePath != held || !onDisk(lf, held) {
		t.Fatalf("row %s %s, held %v", r.State, r.RelativePath, onDisk(lf, held))
	}
}
