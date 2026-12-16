package importer

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func slotOfDownload(t *testing.T, w world) mediafiles.Slot {
	t.Helper()
	var sl mediafiles.Slot
	if err := mediafiles.LoadSlot(context.Background(), w.s.Read(), w.slotID, &sl); err != nil {
		t.Fatal(err)
	}
	return sl
}

// #1848: a share mounted at the Library folder that is not mounted (the folder
// is there but empty while the Library knows files in it) makes the import
// wait: nothing is written into the folder, the Slot stays importing for the
// stranded-imports loop, and once the share is back the import goes on.
func TestImportWaitsWhileShareIsDown(t *testing.T) {
	w, _, _ := upgradeWorld(t, "Dune.Part.Two.2024.2160p.WEB.H264-HOLYARRS", "Dune.Part.Two.2024.2160p.WEB.H264-HOLYARRS",
		"Dune.Part.Two.2024.720p.WEB.H264-OTHER")
	ctx := context.Background()
	share := filepath.Join(t.TempDir(), "share")
	if err := os.Rename(w.lib, share); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(w.lib, 0o755); err != nil { // the empty mount point
		t.Fatal(err)
	}
	im := &Importer{Store: w.s}
	_, err := im.Import(ctx, w.dlID, false, domain.System)
	if !errors.Is(err, ErrFolderNotThere) {
		t.Fatalf("want ErrFolderNotThere, got %v", err)
	}
	if ents, _ := os.ReadDir(w.lib); len(ents) != 0 {
		t.Fatalf("written under the unmounted share: %v", ents)
	}
	if sl := slotOfDownload(t, w); sl.State != mediafiles.SlotImporting {
		t.Fatalf("slot %s", sl.State)
	}
	var n int
	_ = w.s.ReadEvents().QueryRowContext(ctx, "SELECT count(*) FROM events WHERE kind = ? AND json_extract(data, '$.reason') = 'the folder is empty'", domain.EventFolderUnreachable).Scan(&n)
	if n != 1 {
		t.Fatalf("warning events %d", n)
	}
	// The share is back.
	if err := os.Remove(w.lib); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(share, w.lib); err != nil {
		t.Fatal(err)
	}
	imp, err := im.Import(ctx, w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("after the share is back %+v %v", imp, err)
	}
	if sl := slotOfDownload(t, w); sl.State != mediafiles.SlotInLibrary {
		t.Fatalf("slot %s", sl.State)
	}
}

// #1848: a Library folder that does not exist is never made again by an
// import, and the job does not count it as a failure.
func TestImportNeverRecreatesMissingLibraryFolder(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	if err := os.RemoveAll(w.lib); err != nil {
		t.Fatal(err)
	}
	_, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System)
	if !errors.Is(err, ErrFolderNotThere) {
		t.Fatalf("want ErrFolderNotThere, got %v", err)
	}
	if _, err := os.Stat(w.lib); !os.IsNotExist(err) {
		t.Fatalf("the Library folder was made again: %v", err)
	}
}

// A new Library folder the Library knows nothing in is not "unmounted".
func TestFolderThereNewEmptyFolder(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	var lf mediafiles.LibraryFolder
	if err := w.s.Read().QueryRowContext(ctx, "SELECT id, path FROM library_folders LIMIT 1").Scan(&lf.ID, &lf.Path); err != nil {
		t.Fatal(err)
	}
	if err := FolderThere(ctx, w.s.Read(), lf); err != nil {
		t.Fatalf("new empty folder: %v", err)
	}
}

// A title removed with its files left on disk lets go of them: once someone
// deletes those files, the empty folder is not taken for an unmounted share.
func TestFolderThereSkipsRemovedTitles(t *testing.T) {
	w, _, oldID := upgradeWorld(t, "Dune.Part.Two.2024.2160p.WEB.H264-HOLYARRS", "Dune.Part.Two.2024.2160p.WEB.H264-HOLYARRS",
		"Dune.Part.Two.2024.720p.WEB.H264-OTHER")
	ctx := context.Background()
	var lf mediafiles.LibraryFolder
	if err := w.s.Read().QueryRowContext(ctx, "SELECT lf.id, lf.path FROM library_folders lf JOIN versions v ON v.library_folder_id = lf.id JOIN files f ON f.version_id = v.id WHERE f.id = ?", oldID).Scan(&lf.ID, &lf.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(lf.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lf.Path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := FolderThere(ctx, w.s.Read(), lf); !errors.Is(err, ErrFolderNotThere) {
		t.Fatalf("title still in the Library: want ErrFolderNotThere, got %v", err)
	}
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET state = 'removed' WHERE id = (SELECT v.title_id FROM versions v JOIN files f ON f.version_id = v.id WHERE f.id = ?)", oldID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := FolderThere(ctx, w.s.Read(), lf); err != nil {
		t.Fatalf("removed title: %v", err)
	}
	// Held files on disk in the holding folder (the last title deleted with
	// its files) show the folder is mounted; the same folder without them is not.
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET state = 'active' WHERE id = (SELECT v.title_id FROM versions v JOIN files f ON f.version_id = v.id WHERE f.id = ?)", oldID)
		if err == nil {
			_, err = tx.Exec("UPDATE files SET state = 'gone', relative_path = ? WHERE id = ?", HoldingDir+"/2026-01-01/old.mkv", oldID)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := FolderThere(ctx, w.s.Read(), lf); !errors.Is(err, ErrFolderNotThere) {
		t.Fatalf("held file, empty folder: want ErrFolderNotThere, got %v", err)
	}
	if err := os.MkdirAll(filepath.Join(lf.Path, HoldingDir, "2026-01-01"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Something else in the holding folder proves nothing (#1850).
	if err := os.WriteFile(filepath.Join(lf.Path, HoldingDir, "2026-01-01", "other.mkv"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := FolderThere(ctx, w.s.Read(), lf); !errors.Is(err, ErrFolderNotThere) {
		t.Fatalf("another file in the holding folder: want ErrFolderNotThere, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(lf.Path, HoldingDir, "2026-01-01", "old.mkv"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := FolderThere(ctx, w.s.Read(), lf); err != nil {
		t.Fatalf("held file in the holding folder: %v", err)
	}
}

// #1849: when the replacement is not placed and the old copy cannot be put
// back, its row follows it into the holding folder, marked so the clean-up
// keeps it, its Slot no longer claims it, and a warning is left.
func TestFailedPutBackIsRecorded(t *testing.T) {
	w, _, oldID := upgradeWorld(t, "Dune.Part.Two.2024.1080p.WEB.H264.PROPER-HOLYARRS", "Dune.Part.Two.2024.1080p.WEB.H264.PROPER-HOLYARRS",
		"Dune - Part Two (2024) 1080p WEB")
	ctx := context.Background()
	target := filepath.Join(w.lib, "Dune - Part Two (2024)", "Dune - Part Two (2024) 1080p WEB.mkv")
	fail := func(string, string) error { return errors.New("injected") }
	crashAt = func(stage string) error {
		if stage == "placed" { // something takes the old place before it is put back
			return os.WriteFile(target, []byte("in the way"), 0o644)
		}
		return nil
	}
	t.Cleanup(func() { crashAt = nil })
	im := &Importer{Store: w.s, Ops: Ops{Link: fail, Copy: fail, Move: fail}}
	if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	var old mediafiles.File
	_ = database.Get(ctx, w.s.Read(), "files", oldID, &old)
	var unresolved int
	_ = w.s.Read().QueryRowContext(ctx, "SELECT hold_unresolved FROM files WHERE id = ?", oldID).Scan(&unresolved)
	if old.State != "replaced" || !strings.HasPrefix(old.RelativePath, HoldingDir+"/") || unresolved != 1 {
		t.Fatalf("old row %s %s unresolved %d", old.State, old.RelativePath, unresolved)
	}
	if fi, err := os.Stat(filepath.Join(w.lib, filepath.FromSlash(old.RelativePath))); err != nil || fi.Size() != 100 {
		t.Fatalf("the old copy is not where its row says: %v", err)
	}
	if sl := slotOfDownload(t, w); sl.FileID != nil {
		t.Fatalf("slot still claims file %d", *sl.FileID)
	}
	var n int
	_ = w.s.ReadEvents().QueryRowContext(ctx, "SELECT count(*) FROM events WHERE kind = 'file_hold_failed' AND json_extract(data, '$.file_id') = ?", oldID).Scan(&n)
	var held int
	_ = w.s.ReadEvents().QueryRowContext(ctx, "SELECT count(*) FROM events WHERE kind = ? AND json_extract(data, '$.to') = ?", domain.EventFileHeld, old.RelativePath).Scan(&held)
	if n != 1 || held != 1 {
		t.Fatalf("warning %d held %d", n, held)
	}
}
