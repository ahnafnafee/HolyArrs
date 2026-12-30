package library

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// unmount empties the Library folder but keeps the folder itself, as a share
// mounted at it looks while it is not mounted (#1850).
func unmount(t *testing.T, lf mediafiles.LibraryFolder) {
	t.Helper()
	ents, err := os.ReadDir(lf.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if err := os.RemoveAll(filepath.Join(lf.Path, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
}

func setFile(t *testing.T, s *database.Store, id int64, q string, args ...any) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(q, append(args, id)...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// #1850: reading Recently deleted while the share is not mounted at the
// Library folder leaves its rows alone; once the share is back they list.
func TestHeldListKeepsRowsWhileShareIsDown(t *testing.T) {
	svc, s, lf, _, fs := deleteWorld(t)
	ctx := context.Background()
	h := importer.HoldingDir + "/" + svc.now().Format("2006-01-02") + "/Dune - Part Two (2024)/old copy.mkv"
	setFile(t, s, fs[1].ID, "UPDATE files SET state = 'replaced', relative_path = ? WHERE id = ?", h)
	unmount(t, lf)
	// Something made a holding folder on the local disk meanwhile.
	writeFile(t, filepath.Join(lf.Path, importer.HoldingDir, "other.srt"), "x")
	if l, err := svc.HeldFiles(ctx, 0); err != nil || len(l) != 0 {
		t.Fatalf("list %+v %v", l, err)
	}
	if f := fileRow(t, s, fs[1].ID); f.RelativePath != h || f.State != "replaced" {
		t.Fatalf("row rewritten while the share was down: %+v", f)
	}
	// The share is back: the file is listed with Restore.
	writeFile(t, filepath.Join(lf.Path, "Dune - Part Two (2024)", "Dune - Part Two (2024) 1080p BluRay.mkv"), "x")
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(h)), "x")
	if l, err := svc.HeldFiles(ctx, 0); err != nil || len(l) != 1 || l[0].ID != fs[1].ID {
		t.Fatalf("after the share is back %+v %v", l, err)
	}
}

// #1850: the clean-up never empties a day folder of a holding folder seen
// while the share is down (a local one), nor marks the share's rows gone.
func TestCleanHoldingWaitsWhileShareIsDown(t *testing.T) {
	svc, s, lf, _, fs := deleteWorld(t)
	ctx := context.Background()
	rules, err := importer.ReadFileRules(ctx, s.Read())
	if err != nil || rules.HoldingDays == 0 {
		t.Fatalf("rules %+v %v", rules, err)
	}
	day := svc.now().AddDate(0, 0, -rules.HoldingDays-2).Format("2006-01-02")
	h := importer.HoldingDir + "/" + day + "/Dune - Part Two (2024)/old copy.mkv"
	setFile(t, s, fs[1].ID, "UPDATE files SET state = 'gone', relative_path = ? WHERE id = ?", h)
	unmount(t, lf)
	local := filepath.Join(lf.Path, importer.HoldingDir, day, "local.mkv")
	writeFile(t, local, "x")
	if n, err := svc.CleanHolding(ctx, domain.System); err != nil || n != 0 {
		t.Fatalf("cleaned %d %v", n, err)
	}
	if _, err := os.Stat(local); err != nil {
		t.Fatalf("local day folder emptied: %v", err)
	}
	if f := fileRow(t, s, fs[1].ID); f.RelativePath != h {
		t.Fatalf("row marked gone while the share was down: %+v", f)
	}
}

// #1849: an old copy that could not be put back is kept by the clean-up,
// shows no expiry, and Restore brings it back and clears the mark.
func TestCleanHoldingKeepsUnresolvedHold(t *testing.T) {
	svc, s, lf, _, fs := deleteWorld(t)
	ctx := context.Background()
	rules, _ := importer.ReadFileRules(ctx, s.Read())
	day := svc.now().AddDate(0, 0, -rules.HoldingDays-2)
	h := importer.HoldingDir + "/" + day.Format("2006-01-02") + "/Dune - Part Two (2024)/old copy.mkv"
	if err := os.Rename(filepath.Join(lf.Path, filepath.FromSlash(fs[1].RelativePath)), filepath.Join(lf.Path, filepath.FromSlash(h))); err != nil {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(lf.Path, filepath.FromSlash(h))), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(h)), "x")
		_ = os.Remove(filepath.Join(lf.Path, filepath.FromSlash(fs[1].RelativePath)))
	}
	setFile(t, s, fs[1].ID, "UPDATE files SET state = 'replaced', relative_path = ?, hold_unresolved = 1, updated_at = ? WHERE id = ?", h, database.FormatTime(day))
	if n, err := svc.CleanHolding(ctx, domain.System); err != nil || n != 0 || !onDisk(lf, h) {
		t.Fatalf("cleaned %d %v; still there %v", n, err, onDisk(lf, h))
	}
	l, err := svc.HeldFiles(ctx, 0)
	if err != nil || len(l) != 1 || l[0].ExpiresAt != nil {
		t.Fatalf("list %+v %v", l, err)
	}
	if res, _, err := svc.RestoreHeld(ctx, []int64{fs[1].ID}, "", domain.System); err != nil || len(res) != 1 || res[0].Result != "" && res[0].Result != "restored" {
		t.Fatalf("restore %+v %v", res, err)
	}
	var unresolved int
	_ = s.Read().QueryRowContext(ctx, "SELECT hold_unresolved FROM files WHERE id = ?", fs[1].ID).Scan(&unresolved)
	if f := fileRow(t, s, fs[1].ID); f.State != "present" || f.RelativePath != fs[1].RelativePath || unresolved != 0 {
		t.Fatalf("after restore %+v unresolved %d", f, unresolved)
	}
}

// An old copy that could not be put back leaves its Slot empty, and Rejected when
// the download was refused for good. Restore fills that Slot again. A Rejected
// Slot that has a file keeps it.
func TestRestoreFillsARejectedSlot(t *testing.T) {
	for _, full := range []bool{false, true} {
		svc, s, lf, _, fs := deleteWorld(t)
		ctx := context.Background()
		h := importer.HoldingDir + "/" + svc.now().Format("2006-01-02") + "/" + fs[1].RelativePath
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(h)), "x")
		if err := os.Remove(filepath.Join(lf.Path, filepath.FromSlash(fs[1].RelativePath))); err != nil {
			t.Fatal(err)
		}
		setFile(t, s, fs[1].ID, "UPDATE files SET state = 'replaced', relative_path = ?, hold_unresolved = 1 WHERE id = ?", h)
		var has any
		want := fs[1].ID
		if full {
			has, want = fs[0].ID, fs[0].ID
		}
		setFile(t, s, fs[1].SlotIDs[0], "UPDATE slots SET state = 'rejected', file_id = ? WHERE id = ?", has)
		if res, _, err := svc.RestoreHeld(ctx, []int64{fs[1].ID}, "", domain.System); err != nil || len(res) != 1 || res[0].Result != "restored" {
			t.Fatalf("restore %+v %v", res, err)
		}
		var state string
		var file sql.NullInt64
		if err := s.Read().QueryRow("SELECT state, file_id FROM slots WHERE id = ?", fs[1].SlotIDs[0]).Scan(&state, &file); err != nil {
			t.Fatal(err)
		}
		if file.Int64 != want || !full && state != "in_library" {
			t.Fatalf("full %v: slot %s, file %v", full, state, file)
		}
	}
}
