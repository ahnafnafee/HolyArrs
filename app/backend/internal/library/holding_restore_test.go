package library

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// A deleted movie's held files are listed with where they came from, and a
// restore puts them back and brings the movie back to the Library.
func TestRestoreHeldBringsTheMovieBack(t *testing.T) {
	svc, s, lf, id, fs := deleteWorld(t)
	ctx := context.Background()
	oldCreated := "2025-01-01T00:00:00Z"
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET created_at = ? WHERE id = ?", oldCreated, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	held, err := svc.HeldFiles(ctx, 0)
	if err != nil || len(held) != 2 {
		t.Fatalf("held %+v %v", held, err)
	}
	h := held[0]
	if !h.TitleDeleted || h.TitleID != id || h.ExpiresAt == nil || h.ExpiresAt.Format("2006-01-02") != "2026-10-20" {
		t.Fatalf("held %+v", h)
	}
	// A taken place is never overwritten.
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(fs[1].RelativePath)), "someone")
	res, back, err := svc.RestoreHeld(ctx, []int64{fs[0].ID, fs[1].ID, 999}, "", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 3 || res[0].Result != "restored" || !strings.Contains(res[1].Result, "already") || res[2].Result != "not in a holding folder" {
		t.Fatalf("results %+v", res)
	}
	if len(back) != 1 || back[0] != id {
		t.Fatalf("back %v", back)
	}
	if !onDisk(lf, fs[0].RelativePath) {
		t.Fatal("not back on disk")
	}
	if f := fileRow(t, s, fs[0].ID); f.State != "present" || f.RelativePath != fs[0].RelativePath {
		t.Fatalf("row %+v", f)
	}
	var ti mediafiles.Title
	_ = database.Get(ctx, s.Read(), "titles", id, &ti)
	if ti.State != "active" {
		t.Fatalf("title %s", ti.State)
	}
	// It does not look newly added (#3010).
	if got := database.FormatTime(ti.CreatedAt); !strings.HasPrefix(got, "2025-01-01T") {
		t.Fatalf("created_at = %v, want %v", got, oldCreated)
	}
	if keep, err := mediafiles.TitleKeep(ctx, s.Read(), id); err != nil || keep || res[0].Kept {
		t.Fatalf("keep %v %v %+v: only a delete HolyArrs made on its own sets it", keep, err, res[0])
	}
	if sl := slotsOf(t, s, id); sl[0].State != mediafiles.SlotInLibrary {
		t.Fatalf("slot %s", sl[0].State)
	}
	if b, _ := os.ReadFile(filepath.Join(lf.Path, filepath.FromSlash(fs[1].RelativePath))); string(b) != "someone" {
		t.Fatal("overwrote a file")
	}
	if held, _ := svc.HeldFiles(ctx, 0); len(held) != 1 || held[0].ID != fs[1].ID {
		t.Fatalf("still held %+v", held)
	}
}

// a copy an upgrade replaced waits in the same holding folder; it is
// listed with what replaced it and can be restored, never over the new copy.
func TestRestoreHeldListsReplacedCopies(t *testing.T) {
	svc, s, lf, id, fs := deleteWorld(t)
	ctx := context.Background()
	old, newer := fs[1], fs[0]
	day := svc.now().Format("2006-01-02")
	held := importer.HoldingDir + "/" + day + "/" + old.RelativePath
	if err := os.MkdirAll(filepath.Dir(filepath.Join(lf.Path, filepath.FromSlash(held))), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(lf.Path, filepath.FromSlash(old.RelativePath)), filepath.Join(lf.Path, filepath.FromSlash(held))); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET state = 'replaced', relative_path = ? WHERE id = ?", held, old.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_ = s.AddEvent(ctx, &database.Event{Kind: "file_replaced", Data: map[string]any{"old_file_id": old.ID, "new_file_id": newer.ID}})
	list, err := svc.HeldFiles(ctx, 0)
	if err != nil || len(list) != 1 || list[0].ID != old.ID || !list[0].Replaced || list[0].ReplacedBy != newer.RelativePath || list[0].Path != old.RelativePath {
		t.Fatalf("held %+v %v", list, err)
	}
	// Its spot taken by the new copy: said so, nothing overwritten.
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(old.RelativePath)), "new")
	res, _, err := svc.RestoreHeld(ctx, []int64{old.ID}, "", domain.System)
	if err != nil || len(res) != 1 || !strings.Contains(res[0].Result, "already") {
		t.Fatalf("taken %+v %v", res, err)
	}
	_ = os.Remove(filepath.Join(lf.Path, filepath.FromSlash(old.RelativePath)))
	// Its own name is free, but the better copy (another name) still holds
	// the place: asked, not quietly kept beside it.
	res, _, err = svc.RestoreHeld(ctx, []int64{old.ID}, "", domain.System)
	if err != nil || !res[0].Taken || !res[0].CanSwap || onDisk(lf, old.RelativePath) {
		t.Fatalf("asked %+v %v", res, err)
	}
	res, _, err = svc.RestoreHeld(ctx, []int64{old.ID}, RestoreBoth, domain.System)
	if err != nil || res[0].Result != "restored" || !onDisk(lf, old.RelativePath) || !onDisk(lf, newer.RelativePath) {
		t.Fatalf("restore %+v %v", res, err)
	}
	if f := fileRow(t, s, old.ID); f.State != "present" || f.RelativePath != old.RelativePath {
		t.Fatalf("row %+v", f)
	}
	_ = id
}

// The upgrade renamed the file (new quality in the name); Swap back
// sends the better copy to Recently deleted and the old copy returns under
// its own name. Upgraded twice: each copy comes back the same way.
func TestRestoreReplacedOtherNameSwapAndUpgradeTwice(t *testing.T) {
	svc, s, lf, id, fs := deleteWorld(t)
	ctx := context.Background()
	old, newer := fs[1], fs[0]
	day := svc.now().Format("2006-01-02")
	hold := func(f int64, rel string) string {
		h := importer.HoldingDir + "/" + day + "/" + rel
		if err := os.MkdirAll(filepath.Dir(filepath.Join(lf.Path, filepath.FromSlash(h))), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(lf.Path, filepath.FromSlash(rel)), filepath.Join(lf.Path, filepath.FromSlash(h))); err != nil {
			t.Fatal(err)
		}
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE files SET state = 'replaced', relative_path = ? WHERE id = ?", h, f)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return h
	}
	hold(old.ID, old.RelativePath)
	_ = s.AddEvent(ctx, &database.Event{Kind: "file_replaced", Data: map[string]any{"old_file_id": old.ID, "new_file_id": newer.ID, "from": old.RelativePath}})
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'in_library', file_id = ? WHERE id IN (SELECT id FROM slots WHERE item_id IN (SELECT id FROM items WHERE title_id = ?) LIMIT 1)", newer.ID, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	res, _, err := svc.RestoreHeld(ctx, []int64{old.ID}, RestoreSwap, domain.System)
	if err != nil || res[0].Result != "restored" || !onDisk(lf, old.RelativePath) || onDisk(lf, newer.RelativePath) {
		t.Fatalf("swap %+v %v", res, err)
	}
	if f := fileRow(t, s, newer.ID); f.State != "replaced" {
		t.Fatalf("newer %+v", f)
	}
	var onOld int
	_ = s.Read().QueryRowContext(ctx, "SELECT count(*) FROM slots WHERE file_id = ?", old.ID).Scan(&onOld)
	if onOld == 0 {
		t.Fatal("slot did not follow")
	}
	// The better copy waits now and remembers its own name; swapping again
	// puts it back and sends the old one away: a second round trip works.
	l, _ := svc.HeldFiles(ctx, id)
	if len(l) != 1 || l[0].ID != newer.ID || l[0].Path != newer.RelativePath {
		t.Fatalf("held %+v", l)
	}
	res, _, err = svc.RestoreHeld(ctx, []int64{newer.ID}, RestoreSwap, domain.System)
	if err != nil || res[0].Result != "restored" || !onDisk(lf, newer.RelativePath) || onDisk(lf, old.RelativePath) {
		t.Fatalf("swap again %+v %v", res, err)
	}
}

// The badge never counts a day that is already emptied, even once the
// keep setting grows past it.
func TestHeldCountSkipsEmptiedDays(t *testing.T) {
	svc, s, lf, _, fs := deleteWorld(t)
	ctx := context.Background()
	h := importer.HoldingDir + "/" + svc.now().Format("2006-01-02") + "/" + fs[1].RelativePath
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET state = 'gone', relative_path = ? WHERE id = ?", h, fs[1].ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.HeldCount(ctx, 0); err != nil || n != 0 {
		t.Fatalf("emptied day counted %d %v", n, err)
	}
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(h)), "x")
	if n, _ := svc.HeldCount(ctx, 0); n != 1 {
		t.Fatalf("held day %d", n)
	}
}

// A replaced copy whose place the newer copy took comes back by a
// swap (the newer copy goes to Recently deleted, the Slot follows) or
// beside it under a free name; nothing is overwritten.
func TestRestoreReplacedSwapAndKeepBoth(t *testing.T) {
	svc, s, lf, id, fs := deleteWorld(t)
	ctx := context.Background()
	old, newer := fs[1], fs[0]
	day := svc.now().Format("2006-01-02")
	held := importer.HoldingDir + "/" + day + "/" + newer.RelativePath + ".1"
	if err := os.MkdirAll(filepath.Dir(filepath.Join(lf.Path, filepath.FromSlash(held))), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(lf.Path, filepath.FromSlash(old.RelativePath)), filepath.Join(lf.Path, filepath.FromSlash(held))); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET state = 'replaced', relative_path = ? WHERE id = ?", held, old.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// The old copy had the same name as the newer one; its held name got a .1.
	_ = s.AddEvent(ctx, &database.Event{Kind: "file_replaced", Data: map[string]any{"old_file_id": old.ID, "new_file_id": newer.ID, "from": newer.RelativePath}})
	if n, err := svc.HeldCount(ctx, 0); err != nil || n != 1 {
		t.Fatalf("count %d %v", n, err)
	}
	if n, _ := svc.HeldCount(ctx, id+1000); n != 0 {
		t.Fatalf("other title count %d", n)
	}
	if l, _ := svc.HeldFiles(ctx, id); len(l) != 1 || l[0].Path != newer.RelativePath {
		t.Fatalf("list %+v", l)
	}
	res, _, err := svc.RestoreHeld(ctx, []int64{old.ID}, "", domain.System)
	if err != nil || !res[0].Taken || !res[0].CanSwap {
		t.Fatalf("taken %+v %v", res, err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'in_library', file_id = ? WHERE id IN (SELECT id FROM slots WHERE item_id IN (SELECT id FROM items WHERE title_id = ?) LIMIT 1)", newer.ID, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	res, _, err = svc.RestoreHeld(ctx, []int64{old.ID}, RestoreSwap, domain.System)
	if err != nil || res[0].Result != "restored" {
		t.Fatalf("swap %+v %v", res, err)
	}
	if f := fileRow(t, s, old.ID); f.State != "present" || f.RelativePath != newer.RelativePath {
		t.Fatalf("old row %+v", f)
	}
	if f := fileRow(t, s, newer.ID); f.State != "replaced" || !strings.HasPrefix(f.RelativePath, importer.HoldingDir+"/") {
		t.Fatalf("newer row %+v", f)
	}
	var onOld int
	_ = s.Read().QueryRowContext(ctx, "SELECT count(*) FROM slots WHERE file_id = ?", old.ID).Scan(&onOld)
	if onOld == 0 {
		t.Fatal("slot did not follow the swap")
	}
	// The newer copy is now held and can come back beside it.
	res, _, err = svc.RestoreHeld(ctx, []int64{newer.ID}, RestoreBoth, domain.System)
	if err != nil || res[0].Result != "restored" || !strings.Contains(res[0].Path, " (2)") || !onDisk(lf, res[0].Path) || !onDisk(lf, newer.RelativePath) {
		t.Fatalf("both %+v %v", res, err)
	}
}

// An old single comes back for its own episode only, although the double that
// replaced it fills two: the double stays for the other one, and leaves only
// when the single needs its very name.
func TestRestoreSwapLeavesTheOtherEpisodeItsCopy(t *testing.T) {
	for what, sameName := range map[string]bool{"other name": false, "same name": true} {
		for _, state := range []mediafiles.SlotState{mediafiles.SlotInLibrary, mediafiles.SlotDownloading} {
			t.Run(what+", "+string(state), func(t *testing.T) {
				svc, s, lf, id, fs := deleteWorld(t)
				ctx := context.Background()
				single, double := fs[1], fs[0]
				from := single.RelativePath
				if sameName {
					from = double.RelativePath
				}
				held := importer.HoldingDir + "/" + svc.now().Format("2006-01-02") + "/" + from + ".1"
				heldAt := filepath.Join(lf.Path, filepath.FromSlash(held))
				if err := os.MkdirAll(filepath.Dir(heldAt), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(filepath.Join(lf.Path, filepath.FromSlash(single.RelativePath)), heldAt); err != nil {
					t.Fatal(err)
				}
				first := slotsOf(t, s, id)[0].ID
				var second int64
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					r, err := tx.Exec(`INSERT INTO items (title_id, kind, numbers, source_ids, created_at, created_by, updated_at, updated_by)
						SELECT title_id, kind, numbers, source_ids, created_at, created_by, updated_at, updated_by FROM items WHERE title_id = ? LIMIT 1`, id)
					if err != nil {
						return err
					}
					item, _ := r.LastInsertId()
					if r, err = tx.Exec(`INSERT INTO slots (item_id, version_id, state, file_id, created_at, created_by, updated_at, updated_by)
						SELECT ?, version_id, ?, ?, created_at, created_by, updated_at, updated_by FROM slots WHERE id = ?`, item, state, double.ID, first); err != nil {
						return err
					}
					second, _ = r.LastInsertId()
					for _, q := range []struct {
						sql  string
						args []any
					}{
						{"UPDATE slots SET state = 'in_library', file_id = ? WHERE id = ?", []any{double.ID, first}},
						{"UPDATE files SET state = 'replaced', relative_path = ?, slot_ids = json_array(?) WHERE id = ?", []any{held, first, single.ID}},
						{"UPDATE files SET slot_ids = json_array(?, ?) WHERE id = ?", []any{first, second, double.ID}},
					} {
						if _, err := tx.Exec(q.sql, q.args...); err != nil {
							return err
						}
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				_ = s.AddEvent(ctx, &database.Event{Kind: "file_replaced", Data: map[string]any{"old_file_id": single.ID, "new_file_id": double.ID, "from": from}})
				res, _, err := svc.RestoreHeld(ctx, []int64{single.ID}, RestoreSwap, domain.System)
				if err != nil || res[0].Result != "restored" || !onDisk(lf, from) {
					t.Fatalf("swap %+v %v", res, err)
				}
				var a, b mediafiles.Slot
				if err := database.Get(ctx, s.Read(), "slots", first, &a); err != nil {
					t.Fatal(err)
				}
				if err := database.Get(ctx, s.Read(), "slots", second, &b); err != nil {
					t.Fatal(err)
				}
				if a.FileID == nil || *a.FileID != single.ID || a.State != mediafiles.SlotInLibrary {
					t.Errorf("the restored episode: %+v", a)
				}
				f := fileRow(t, s, double.ID)
				if sameName {
					want := state
					if state == mediafiles.SlotInLibrary {
						want = mediafiles.SlotWanted
					}
					if b.FileID != nil || b.State != want || f.State != "replaced" || !onDisk(lf, f.RelativePath) {
						t.Errorf("the other episode is %s with file %v, want %s with none; the double is %s", b.State, b.FileID, want, f.State)
					}
					return
				}
				if b.FileID == nil || *b.FileID != double.ID || b.State != state {
					t.Errorf("the other episode is %s with file %v, want %s with file %d", b.State, b.FileID, state, double.ID)
				}
				if f.State != "present" || f.RelativePath != double.RelativePath || !onDisk(lf, f.RelativePath) || !slices.Equal(f.SlotIDs, []int64{second}) {
					t.Errorf("the double is %+v, want it in place for the other episode alone", f)
				}
			})
		}
	}
}

// An old copy whose own Slot is gone, since its episode left the show and came
// back, still takes over from the newer copy.
func TestRestoreSwapWithASlotThatIsGone(t *testing.T) {
	svc, s, lf, id, fs := deleteWorld(t)
	ctx := context.Background()
	old, newer := fs[1], fs[0]
	held := importer.HoldingDir + "/" + svc.now().Format("2006-01-02") + "/" + old.RelativePath
	if err := os.MkdirAll(filepath.Dir(filepath.Join(lf.Path, filepath.FromSlash(held))), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(lf.Path, filepath.FromSlash(old.RelativePath)), filepath.Join(lf.Path, filepath.FromSlash(held))); err != nil {
		t.Fatal(err)
	}
	slot := slotsOf(t, s, id)[0].ID
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE files SET state = 'replaced', relative_path = ?, slot_ids = json_array(?) WHERE id = ?", held, slot+1000, old.ID); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET state = 'in_library', file_id = ? WHERE id = ?", newer.ID, slot)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_ = s.AddEvent(ctx, &database.Event{Kind: "file_replaced", Data: map[string]any{"old_file_id": old.ID, "new_file_id": newer.ID, "from": old.RelativePath}})
	if res, _, err := svc.RestoreHeld(ctx, []int64{old.ID}, RestoreSwap, domain.System); err != nil || res[0].Result != "restored" {
		t.Fatalf("swap %+v %v", res, err)
	}
	if sl := slotsOf(t, s, id)[0]; sl.FileID == nil || *sl.FileID != old.ID || sl.State != mediafiles.SlotInLibrary {
		t.Errorf("the Slot is %+v, want it on the restored copy", sl)
	}
	if f := fileRow(t, s, newer.ID); f.State != "replaced" {
		t.Errorf("the newer copy is %s, want replaced", f.State)
	}
}

// A file of another title at the place is never swapped out (its
// title's slots would be rewired): only "keep both" is offered.
func TestRestoreNeverSwapsAnotherTitlesFile(t *testing.T) {
	svc, s, lf, _, fs := deleteWorld(t)
	ctx := context.Background()
	old, other := fs[1], fs[0]
	otherTitle, err := AddMovie(ctx, s, future, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	day := svc.now().Format("2006-01-02")
	held := importer.HoldingDir + "/" + day + "/" + other.RelativePath + ".1"
	if err := os.MkdirAll(filepath.Dir(filepath.Join(lf.Path, filepath.FromSlash(held))), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(lf.Path, filepath.FromSlash(old.RelativePath)), filepath.Join(lf.Path, filepath.FromSlash(held))); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE files SET state = 'gone', relative_path = ? WHERE id = ?", held, old.ID); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE versions SET library_folder_id = ? WHERE title_id = ?", lf.ID, otherTitle); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE files SET version_id = (SELECT id FROM versions WHERE title_id = ? LIMIT 1) WHERE id = ?", otherTitle, other.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_ = s.AddEvent(ctx, &database.Event{Kind: domain.EventFileHeld, Data: map[string]any{"file_id": old.ID, "to": held, "from": other.RelativePath}})
	res, _, err := svc.RestoreHeld(ctx, []int64{old.ID}, RestoreSwap, domain.System)
	if err != nil || !res[0].Taken || res[0].CanSwap {
		t.Fatalf("swap of another title's file %+v %v", res, err)
	}
	if f := fileRow(t, s, other.ID); f.State != "present" || f.RelativePath != other.RelativePath {
		t.Fatalf("other title's file moved %+v", f)
	}
	res, _, err = svc.RestoreHeld(ctx, []int64{old.ID}, RestoreBoth, domain.System)
	if err != nil || res[0].Result != "restored" || !strings.Contains(res[0].Path, " (2)") {
		t.Fatalf("both %+v %v", res, err)
	}
}

// Delete now leaves the badge at what is still held: a new replaced file
// on the same day recreates the day folder, and the emptied rows stay out.
func TestHeldCountAfterDeleteNow(t *testing.T) {
	svc, s, lf, id, fs := deleteWorld(t)
	ctx := context.Background()
	day := svc.now().Format("2006-01-02")
	hold := func(f *mediafiles.File, name string) string {
		h := importer.HoldingDir + "/" + day + "/" + name
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(h)), "x")
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE files SET state = 'replaced', relative_path = ? WHERE id = ?", h, f.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return h
	}
	h0 := hold(&fs[0], "a.mkv")
	hold(&fs[1], "b.mkv")
	if n, _ := svc.HeldCount(ctx, 0); n != 2 {
		t.Fatalf("before %d", n)
	}
	res, err := svc.DeleteHeld(ctx, []int64{fs[0].ID, fs[1].ID}, domain.System)
	if err != nil || res[0].Result != "deleted" || res[1].Result != "deleted" {
		t.Fatalf("delete %+v %v", res, err)
	}
	if n, _ := svc.HeldCount(ctx, 0); n != 0 {
		t.Fatalf("after delete %d", n)
	}
	// A new file held the same day recreates the day folder: only it counts.
	h2 := hold(&fs[2], "a.mkv") // even under a name a deleted row had
	if n, _ := svc.HeldCount(ctx, 0); n != 1 {
		t.Fatalf("new file same day %d", n)
	}
	if l, _ := svc.HeldFiles(ctx, 0); len(l) != 1 || l[0].ID != fs[2].ID {
		t.Fatalf("list %+v", l)
	}
	// Deleting it too does not clash with the earlier row of that name.
	if res, err := svc.DeleteHeld(ctx, []int64{fs[2].ID}, domain.System); err != nil || res[0].Result != "deleted" {
		t.Fatalf("delete again %+v %v", res, err)
	}
	if n, _ := svc.HeldCount(ctx, 0); n != 0 || h0 != h2 {
		t.Fatalf("after second delete %d", n)
	}
	// Nothing is left to restore once deleted for good.
	if res, _, _ := svc.RestoreHeld(ctx, []int64{fs[0].ID}, "", domain.System); res[0].Result != "not in a holding folder" {
		t.Fatalf("restore deleted %+v", res)
	}
	_ = id
}

// The scheduled clean heals rows an older version left behind, even when
// files are kept forever, so the badge is right without opening the page.
func TestCleanHoldingHealsEmptiedRows(t *testing.T) {
	svc, s, lf, _, fs := deleteWorld(t)
	ctx := context.Background()
	h := importer.HoldingDir + "/" + svc.now().Format("2006-01-02") + "/a.mkv"
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(importer.HoldingDir), "keep.txt"), "x")
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(h))+".other", "x") // the day folder exists
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET state = 'gone', relative_path = ? WHERE id = ?", h, fs[0].ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n, _ := svc.HeldCount(ctx, 0); n != 1 {
		t.Fatalf("stale %d", n)
	}
	if _, err := svc.CleanHolding(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	if n, _ := svc.HeldCount(ctx, 0); n != 0 {
		t.Fatalf("after clean %d", n)
	}
}

// A Library folder whose disk is not there (an unplugged drive) keeps its
// held rows: only a missing file on a present folder counts as emptied.
func TestHeldListKeepsRowsOfMissingFolder(t *testing.T) {
	svc, s, lf, _, fs := deleteWorld(t)
	ctx := context.Background()
	h := importer.HoldingDir + "/" + svc.now().Format("2006-01-02") + "/a.mkv"
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET state = 'replaced', relative_path = ? WHERE id = ?", h, fs[0].ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(lf.Path); err != nil {
		t.Fatal(err)
	}
	_, _ = svc.HeldFiles(ctx, 0)
	var rel string
	_ = s.Read().QueryRowContext(ctx, "SELECT relative_path FROM files WHERE id = ?", fs[0].ID).Scan(&rel)
	if rel != h {
		t.Fatalf("row moved while the folder was missing: %s", rel)
	}
}

// Rows an older version left as held after Delete now are put right when
// the list is read.
func TestHeldListHealsEmptiedRows(t *testing.T) {
	svc, s, lf, _, fs := deleteWorld(t)
	ctx := context.Background()
	day := svc.now().Format("2006-01-02")
	for i, name := range []string{"a.mkv", "b.mkv"} {
		h := importer.HoldingDir + "/" + day + "/" + name
		if i == 1 {
			writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(h)), "x")
		}
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE files SET state = 'gone', relative_path = ? WHERE id = ?", h, fs[i].ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := svc.HeldCount(ctx, 0); n != 2 {
		t.Fatalf("stale count %d", n)
	}
	if l, _ := svc.HeldFiles(ctx, 0); len(l) != 1 {
		t.Fatalf("list %+v", l)
	}
	if n, _ := svc.HeldCount(ctx, 0); n != 1 {
		t.Fatalf("healed count %d", n)
	}
}
