package importer

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// oldAt puts an old copy of size bytes at target, on slot, and returns its id.
func oldAt(t *testing.T, s *database.Store, lib, target string, verID, slot int64, size int) (int64, string) {
	t.Helper()
	rel, err := filepath.Rel(lib, target)
	if err != nil {
		t.Fatal(err)
	}
	rel = filepath.ToSlash(rel)
	write(t, target, size)
	name := strings.TrimSuffix(filepath.Base(target), filepath.Ext(target))
	if filepath.Ext(target) == ".mkv" {
		name = "Copper.Valley.S01E01.480p.HDTV.x264-OLD" // lower than the download, so it is an upgrade
	}
	var id int64
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		f := &mediafiles.File{SlotIDs: []int64{slot}, VersionID: verID, RelativePath: rel, Size: int64(size), AddedAt: time.Now().Add(-time.Hour),
			Languages: []string{}, MediaInfo: map[string]any{}, ReleaseName: &name, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
		var err error
		if id, err = database.Insert(tx, "files", f, domain.System); err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE slots SET file_id = ? WHERE id = ?", id, slot)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id, rel
}

func targets(t *testing.T, s *database.Store, dlID int64) []mediafiles.PlanStep {
	t.Helper()
	dry, err := (&Importer{Store: s}).Import(context.Background(), dlID, true, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var out []mediafiles.PlanStep
	for _, st := range dry.Plan {
		if st.Method == "hardlink" {
			out = append(out, st)
		}
	}
	return out
}

func cutImport(t *testing.T, s *database.Store, dlID int64, stage string) {
	t.Helper()
	crashAt = func(at string) error {
		if at == stage {
			return errors.New("killed")
		}
		return nil
	}
	_, err := (&Importer{Store: s}).Import(context.Background(), dlID, false, domain.System)
	crashAt = nil
	if err == nil {
		t.Fatal("no crash")
	}
}

// keptAside checks the old copy of a row waits in the holding folder, the row
// says so, and the clean-up is told to keep it.
func keptAside(t *testing.T, s *database.Store, lib string, id int64, size int64) {
	t.Helper()
	var f mediafiles.File
	if err := database.Get(context.Background(), s.Read(), "files", id, &f); err != nil {
		t.Fatal(err)
	}
	var unresolved bool
	_ = s.Read().QueryRow("SELECT hold_unresolved FROM files WHERE id = ?", id).Scan(&unresolved)
	fi, err := os.Stat(filepath.Join(lib, filepath.FromSlash(f.RelativePath)))
	if err != nil || fi.Size() != size || f.State != "replaced" || !strings.HasPrefix(f.RelativePath, HoldingDir+"/") || !unresolved {
		t.Fatalf("old copy not kept: %v %s %s unresolved=%v", err, f.State, f.RelativePath, unresolved)
	}
}

func slotFile(t *testing.T, s *database.Store, id int64) (mediafiles.Slot, bool) {
	t.Helper()
	var sl mediafiles.Slot
	if err := database.Get(context.Background(), s.Read(), "slots", id, &sl); err != nil {
		t.Fatal(err)
	}
	return sl, sl.FileID != nil
}

func protect(t *testing.T, s *database.Store, id int64) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET protected = 1 WHERE id = ?", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func again(t *testing.T, s *database.Store, dlID int64) *mediafiles.Import {
	t.Helper()
	imp, err := (&Importer{Store: s}).Import(context.Background(), dlID, false, domain.System)
	if err != nil {
		t.Fatalf("the retry stopped: %v", err)
	}
	var open int
	if err := s.Read().QueryRow("SELECT count(*) FROM imports WHERE state = 'placing'").Scan(&open); err != nil || open != 0 {
		t.Fatalf("%d imports never ended (%v)", open, err)
	}
	return imp
}

// The new episode is at the old copy's place when the retry refuses it: the
// old copy is recorded where it waits, and nothing at its place changes.
func TestShowRetryWithTheNewFileAtTheOldPlace(t *testing.T) {
	for name, cuts := range map[string][]string{"one cut": {"placed"}, "two cuts": {"held", "placed"}} {
		t.Run(name, func(t *testing.T) {
			w := showSetup(t, []int{1}, ep(1))
			target := targets(t, w.s, w.dlID)[0].TargetPath
			id, rel := oldAt(t, w.s, w.lib, target, w.vID, w.slots[1], 100)
			for _, c := range cuts {
				cutImport(t, w.s, w.dlID, c)
			}
			protect(t, w.s, id)
			again(t, w.s, w.dlID)
			if fi, err := os.Stat(filepath.Join(w.lib, filepath.FromSlash(rel))); err != nil || fi.Size() != 2048 {
				t.Fatalf("the file at the old place changed: %v", err)
			}
			keptAside(t, w.s, w.lib, id, 100)
			if sl, has := slotFile(t, w.s, w.slots[1]); has || sl.State == mediafiles.SlotInLibrary {
				t.Fatalf("slot %+v", sl)
			}
		})
	}
}

// Another file took the old copy's place: the retry goes through, records the
// old copy as waiting, and leaves the other file alone. That holds too when
// replaced copies are deleted at once, and History does not call it replaced.
func TestShowRetryWithTheOldPlaceTaken(t *testing.T) {
	for name, atOnce := range map[string]bool{"held": false, "delete at once": true} {
		t.Run(name, func(t *testing.T) {
			w := showSetup(t, []int{1, 2}, ep(1), ep(2))
			rules := DefaultFileRules()
			rules.DeleteAtOnce = atOnce
			if err := SaveFileRules(context.Background(), w.s, rules, domain.System); err != nil {
				t.Fatal(err)
			}
			oldID, rel := oldDouble(t, w, "Copper.Valley.S01E01E02.720p.HDTV.x264-OLD")
			cutImport(t, w.s, w.dlID, "held_late")
			if err := os.Remove(filepath.Join(w.dl, packName, ep(2))); err != nil {
				t.Fatal(err)
			}
			spot := filepath.Join(w.lib, filepath.FromSlash(rel))
			if err := os.WriteFile(spot, []byte("someone else's file"), 0o644); err != nil {
				t.Fatal(err)
			}
			again(t, w.s, w.dlID)
			if b, _ := os.ReadFile(spot); string(b) != "someone else's file" {
				t.Fatal("the other file changed")
			}
			keptAside(t, w.s, w.lib, oldID, 100)
			if sl, has := slotFile(t, w.s, w.slots[2]); has || sl.State == mediafiles.SlotInLibrary {
				t.Fatalf("episode 2: %+v", sl)
			}
			var replaced int
			if err := w.s.ReadEvents().QueryRow("SELECT count(*) FROM events WHERE kind = 'file_replaced'").Scan(&replaced); err != nil || replaced != 0 {
				t.Fatalf("History says replaced %d times (%v)", replaced, err)
			}
			var said int64
			if err := w.s.ReadEvents().QueryRow("SELECT slot_id FROM events WHERE kind = 'file_hold_failed'").Scan(&said); err != nil || said != w.slots[2] {
				t.Fatalf("the warning is on Slot %d, not episode 2's %d (%v)", said, w.slots[2], err)
			}
		})
	}
}

// The share is away at the next start, and the start after that is cut off too:
// the old copy still comes back.
func TestShowOldCopyComesBackAfterShareAwayAndSecondCut(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1))
	target := targets(t, w.s, w.dlID)[0].TargetPath
	id, rel := oldAt(t, w.s, w.lib, target, w.vID, w.slots[1], 100)
	cutImport(t, w.s, w.dlID, "held")
	share := filepath.Join(t.TempDir(), "share")
	if err := os.Rename(w.lib, share); err != nil {
		t.Skip(err)
	}
	if err := os.Mkdir(w.lib, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); !errors.Is(err, ErrFolderNotThere) {
		t.Fatalf("unmounted retry: %v", err)
	}
	if err := os.Remove(w.lib); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(share, w.lib); err != nil {
		t.Fatal(err)
	}
	cutImport(t, w.s, w.dlID, "held")
	protect(t, w.s, id)
	again(t, w.s, w.dlID)
	f := w.file(t, id)
	if fi, err := os.Stat(filepath.Join(w.lib, filepath.FromSlash(rel))); err != nil || fi.Size() != 100 || f.State != "present" || f.RelativePath != rel {
		t.Fatalf("old copy not back: %v %+v", err, f)
	}
}

// Music: the same, with one protected old track after a cut-off upgrade with the
// new tracks already at their places. The other track is upgraded as usual.
func TestAlbumRetryWithTheNewFileAtTheOldPlace(t *testing.T) {
	for name, cuts := range map[string][]string{"one cut": {"placed"}, "two cuts": {"held", "placed"}} {
		t.Run(name, func(t *testing.T) {
			w := albumSetup(t, 1, "01 - Dawn.flac", "02 - Glass River.flac")
			var vid int64
			_ = w.s.Read().QueryRow("SELECT id FROM versions LIMIT 1").Scan(&vid)
			plan := targets(t, w.s, w.dlID)
			var ids []int64
			for i, st := range plan {
				id, _ := oldAt(t, w.s, w.lib, st.TargetPath, vid, w.slots[i], 100)
				ids = append(ids, id)
			}
			for _, c := range cuts {
				cutImport(t, w.s, w.dlID, c)
			}
			protect(t, w.s, ids[0])
			again(t, w.s, w.dlID)
			for i, st := range plan {
				if fi, err := os.Stat(st.TargetPath); err != nil || fi.Size() != 2048 {
					t.Fatalf("track %d: the file at the old place changed: %v", i+1, err)
				}
			}
			keptAside(t, w.s, w.lib, ids[0], 100)
			if sl, has := slotFile(t, w.s, w.slots[0]); has || sl.State == mediafiles.SlotInLibrary {
				t.Fatalf("protected track: %+v", sl)
			}
			var other mediafiles.File
			if err := database.Get(context.Background(), w.s.Read(), "files", ids[1], &other); err != nil {
				t.Fatal(err)
			}
			if fi, err := os.Stat(filepath.Join(w.lib, filepath.FromSlash(other.RelativePath))); err != nil || fi.Size() != 100 || other.State != "replaced" {
				t.Fatalf("other track: %v %+v", err, other)
			}
			if sl, has := slotFile(t, w.s, w.slots[1]); !has || *sl.FileID == ids[1] || sl.State != mediafiles.SlotInLibrary {
				t.Fatalf("other track's slot: %+v", sl)
			}
		})
	}
}

// A file of the old copy's size at its place may be the old copy itself: the
// two stay as they are, as for movies.
func TestShowRetryLeavesACopyOfTheSameSizeAlone(t *testing.T) {
	w := showSetup(t, []int{1, 2}, ep(1), ep(2))
	oldID, rel := oldDouble(t, w, "Copper.Valley.S01E01E02.720p.HDTV.x264-OLD")
	cutImport(t, w.s, w.dlID, "held_late")
	if err := os.Remove(filepath.Join(w.dl, packName, ep(2))); err != nil {
		t.Fatal(err)
	}
	spot := filepath.Join(w.lib, filepath.FromSlash(rel))
	write(t, spot, 100)
	again(t, w.s, w.dlID)
	held, _ := filepath.Glob(filepath.Join(w.lib, HoldingDir, "*", filepath.FromSlash(rel)))
	if f := w.file(t, oldID); f.State != "present" || f.RelativePath != rel || len(held) != 1 {
		t.Fatalf("%+v held %v", f, held)
	}
}

// stuckSaid counts the warnings in History that an old copy could not go back.
func stuckSaid(t *testing.T, s *database.Store) (n int) {
	t.Helper()
	if err := s.ReadEvents().QueryRow("SELECT count(*) FROM events WHERE kind = 'file_hold_failed'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// protectedAlbum is an album upgrade cut off with the new tracks in place. The
// first old track is protected since.
func protectedAlbum(t *testing.T) (albumWorld, int64) {
	t.Helper()
	w := albumSetup(t, 1, "01 - Dawn.flac", "02 - Glass River.flac")
	var vid, first int64
	_ = w.s.Read().QueryRow("SELECT id FROM versions LIMIT 1").Scan(&vid)
	for i, st := range targets(t, w.s, w.dlID) {
		if id, _ := oldAt(t, w.s, w.lib, st.TargetPath, vid, w.slots[i], 100); i == 0 {
			first = id
		}
	}
	cutImport(t, w.s, w.dlID, "placed")
	protect(t, w.s, first)
	return w, first
}

// The retry is cut off as well, after it looked at the old copies and before it
// saved. The next one still knows the old track is protected, and History has
// one warning, not two.
func TestAlbumRetryCutOffBeforeItSaves(t *testing.T) {
	w, first := protectedAlbum(t)
	cutImport(t, w.s, w.dlID, "held_late")
	again(t, w.s, w.dlID)
	keptAside(t, w.s, w.lib, first, 100)
	if sl, has := slotFile(t, w.s, w.slots[0]); has || sl.State != mediafiles.SlotNeedsADecision {
		t.Fatalf("protected track: %+v", sl)
	}
	if n := stuckSaid(t, w.s); n != 1 {
		t.Fatalf("%d warnings", n)
	}
}

// When the old copy's record cannot be saved, the import does not end as if it
// were: it is tried again, and then the old copy is recorded.
func TestAlbumRetryThatCannotRecordTheOldCopy(t *testing.T) {
	w, first := protectedAlbum(t)
	sqlDo := func(q string) {
		if err := w.s.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q); return err }); err != nil {
			t.Fatal(err)
		}
	}
	sqlDo("CREATE TRIGGER no_mark BEFORE UPDATE OF hold_unresolved ON files WHEN NEW.hold_unresolved = 1 BEGIN SELECT RAISE(ABORT, 'disk trouble'); END")
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err == nil {
		t.Error("the import ended without a record of the old copy")
	}
	sqlDo("DROP TRIGGER no_mark")
	again(t, w.s, w.dlID)
	keptAside(t, w.s, w.lib, first, 100)
}

// The new file has the old copy's size and other content: it is not the old copy.
func TestShowRetryWithANewFileOfTheSameSize(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1))
	target := targets(t, w.s, w.dlID)[0].TargetPath
	id, _ := oldAt(t, w.s, w.lib, target, w.vID, w.slots[1], 2048)
	if err := os.WriteFile(target, []byte(strings.Repeat("o", 2048)), 0o644); err != nil {
		t.Fatal(err)
	}
	cutImport(t, w.s, w.dlID, "placed")
	protect(t, w.s, id)
	again(t, w.s, w.dlID)
	keptAside(t, w.s, w.lib, id, 2048)
}

// A rescan before the retry gave the old copy's record the size of the new file
// at its place. The old copy is still told apart from it.
func TestShowRetryAfterARescanReadTheNewFile(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1))
	id, _ := oldAt(t, w.s, w.lib, targets(t, w.s, w.dlID)[0].TargetPath, w.vID, w.slots[1], 100)
	cutImport(t, w.s, w.dlID, "placed")
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET size = 2048 WHERE id = ?", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	protect(t, w.s, id)
	again(t, w.s, w.dlID)
	keptAside(t, w.s, w.lib, id, 100)
}

// The old copy cannot be moved back, since a file is where its folder was: it is
// recorded where it waits.
func TestShowRetryThatCannotMoveTheOldCopyBack(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1))
	target := targets(t, w.s, w.dlID)[0].TargetPath
	id, _ := oldAt(t, w.s, w.lib, target, w.vID, w.slots[1], 100)
	cutImport(t, w.s, w.dlID, "held")
	if err := os.RemoveAll(filepath.Dir(target)); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Dir(target), 5)
	protect(t, w.s, id)
	again(t, w.s, w.dlID)
	keptAside(t, w.s, w.lib, id, 100)
}

// The Downloader names no files at one try, and that try is cut off too. The one
// after it still knows where the old copy waits.
func TestShowRetryAfterATryWithoutFiles(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1))
	id, rel := oldAt(t, w.s, w.lib, targets(t, w.s, w.dlID)[0].TargetPath, w.vID, w.slots[1], 100)
	cutImport(t, w.s, w.dlID, "held")
	var seen string
	if err := w.s.Read().QueryRow("SELECT files_seen FROM downloads WHERE id = ?", w.dlID).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	files := func(v string) {
		if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE downloads SET files_seen = ? WHERE id = ?", v, w.dlID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	files("[]")
	cutImport(t, w.s, w.dlID, "placed")
	files(seen)
	protect(t, w.s, id)
	again(t, w.s, w.dlID)
	if fi, err := os.Stat(filepath.Join(w.lib, filepath.FromSlash(rel))); err != nil || fi.Size() != 100 || w.file(t, id).State != "present" {
		t.Fatalf("old copy not back: %v %+v", err, w.file(t, id))
	}
}

// A Slot that is not part of the import any more and loses its file to a stuck old
// copy is Wanted: it is not in the Library without a file.
func TestStuckOldCopyLeavesNoSlotInLibraryWithoutAFile(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1))
	id, rel := oldDouble(t, w, "Copper.Valley.S01E01E02.720p.HDTV.x264-OLD")
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = CASE id WHEN ? THEN 'importing' ELSE 'in_library' END, good_enough = 1, last_reason = 'placed by hardlink' WHERE file_id = ?", w.slots[1], id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	held := filepath.Join(w.lib, HoldingDir, "2026-12-27", filepath.FromSlash(rel))
	write(t, held, 100)
	(&Importer{Store: w.s}).recordStuckHolds(context.Background(), w.lib, 1, w.slots[1], []stuckHold{{id, rel, held, errors.New("taken")}}, domain.System)
	keptAside(t, w.s, w.lib, id, 100)
	one, has1 := slotFile(t, w.s, w.slots[1])
	two, has2 := slotFile(t, w.s, w.slots[2])
	if has1 || has2 || one.State != mediafiles.SlotImporting || two.State != mediafiles.SlotWanted || two.GoodEnough || two.LastReason != nil {
		t.Fatalf("slots %+v %+v", one, two)
	}
	if DropHeld(context.Background(), w.s, id, nil, domain.System) {
		t.Fatal("delete at once took the only copy")
	}
	keptAside(t, w.s, w.lib, id, 100)
}

// Somebody gave the episode another file by hand after the cut. The retry for the
// other episode does not take that file for the old copy.
func TestShowRetryLeavesAFileImportedByHandSince(t *testing.T) {
	w := showSetup(t, []int{1, 2}, ep(1), ep(2))
	target := targets(t, w.s, w.dlID)[0].TargetPath
	old, _ := oldAt(t, w.s, w.lib, target, w.vID, w.slots[1], 100)
	cutImport(t, w.s, w.dlID, "held")
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE files SET state = 'replaced', relative_path = relative_path || '#replaced-' || id WHERE id = ?", old); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET state = 'in_library', active_download_id = NULL WHERE id = ?", w.slots[1])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	mine, rel := oldAt(t, w.s, w.lib, target, w.vID, w.slots[1], 500)
	again(t, w.s, w.dlID)
	f := w.file(t, mine)
	if fi, err := os.Stat(target); err != nil || fi.Size() != 500 || f.State != "present" || f.RelativePath != rel {
		t.Fatalf("the file imported by hand: %v %+v", err, f)
	}
	if sl, has := slotFile(t, w.s, w.slots[1]); !has || *sl.FileID != mine || sl.State != mediafiles.SlotInLibrary {
		t.Fatalf("episode 1: %+v", sl)
	}
	if sl, has := slotFile(t, w.s, w.slots[2]); !has || sl.State != mediafiles.SlotInLibrary && sl.State != mediafiles.SlotBetterWanted {
		t.Fatalf("episode 2: %+v", sl)
	}
}
