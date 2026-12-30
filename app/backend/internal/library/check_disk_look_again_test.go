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
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// missingThenLookAgain is issue 2709: Heat's file is marked missing while the
// choice is to leave deleted movies, then the choice becomes look again. It
// returns Heat's title and the place its file was moved to.
func missingThenLookAgain(t *testing.T, edit string) (svc *Service, lib string, folderID, heat int64, kept string) {
	t.Helper()
	svc, lib, heat = lookAgainLibrary(t)
	ctx := context.Background()
	looking, err := importer.ReadFileRules(ctx, svc.Store.Read())
	if err != nil {
		t.Fatal(err)
	}
	if err := importer.SaveFileRules(ctx, svc.Store, importer.DefaultFileRules(), domain.System); err != nil {
		t.Fatal(err)
	}
	if edit != "" {
		if err := svc.Store.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(edit); return err }); err != nil {
			t.Fatal(err)
		}
	}
	kept = filepath.Join(t.TempDir(), "heat.avi")
	if err := os.Rename(filepath.Join(lib, "Heat (1995) {tmdb-949}", "heat.avi"), kept); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Missing != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if err := importer.SaveFileRules(ctx, svc.Store, looking, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := svc.Store.Read().QueryRow("SELECT id FROM library_folders").Scan(&folderID); err != nil {
		t.Fatal(err)
	}
	return svc, lib, folderID, heat, kept
}

// heatFile is the id of Heat's File record.
func heatFile(t *testing.T, svc *Service) (id int64) {
	t.Helper()
	if err := svc.Store.Read().QueryRow("SELECT id FROM files WHERE relative_path LIKE 'Heat%'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// A file marked missing before the owner chose look again stays as it is on
// every rescan, the whole Library's and the title's; the disk check lists it
// and makes it wanted again when asked, once.
func TestCheckDiskLooksAgainForEarlierMissing(t *testing.T) {
	svc, _, folder, heat, _ := missingThenLookAgain(t, "")
	ctx := context.Background()
	start, _ := heatSlot(t, svc, heat)
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Missing != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if state, hasFile := heatSlot(t, svc, heat); state != start || !hasFile {
		t.Fatalf("a rescan moved Heat from %s to %s, file kept %v", start, state, hasFile)
	}
	r, err := svc.CheckDisk(ctx, folder)
	if err != nil || r.StillN != 1 || len(r.Still) != 1 || r.Still[0].FileID != heatFile(t, svc) || r.GoneN != 0 || r.BackN != 0 {
		t.Fatalf("report: %+v, %v", r, err)
	}
	if state, _ := heatSlot(t, svc, heat); state != start {
		t.Fatalf("looking changed Heat to %s", state)
	}
	fix := DiskFix{LookAgain: []int64{r.Still[0].FileID, r.Still[0].FileID, 999999}}
	res, err := svc.FixDisk(ctx, folder, fix, domain.System)
	if err != nil || res.LookAgain != 1 || res.Skipped != 2 || res.Missing != 0 {
		t.Fatalf("fix: %+v, %v", res, err)
	}
	if state, hasFile := heatSlot(t, svc, heat); state != "wanted" || hasFile {
		t.Fatalf("Heat is %s, file kept %v", state, hasFile)
	}
	if r, err = svc.CheckDisk(ctx, folder); err != nil || r.StillN != 0 {
		t.Fatalf("after: %+v, %v", r, err)
	}
	if res, err = svc.FixDisk(ctx, folder, fix, domain.System); err != nil || res.LookAgain != 0 || res.Skipped != 3 {
		t.Fatalf("twice: %+v, %v", res, err)
	}
}

// What look again leaves alone is not listed, and is skipped when named anyway.
func TestCheckDiskLookAgainSafeguards(t *testing.T) {
	const heat = "(SELECT id FROM titles WHERE name = 'Heat')"
	for _, tc := range []struct {
		name, edit string
		left       int // counted as still missing, not looked for
	}{
		{"protected", "UPDATE files SET protected = 1 WHERE relative_path LIKE 'Heat%'", 1},
		{"not kept", "UPDATE items SET keep_up_to_date = 0 WHERE title_id = " + heat, 1},
		{"downloading", "UPDATE slots SET state = 'downloading' WHERE item_id IN (SELECT id FROM items WHERE title_id = " + heat + ")", 1},
		{"not a main file", "UPDATE files SET role = 'info' WHERE relative_path LIKE 'Heat%'", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, folder, id, _ := missingThenLookAgain(t, tc.edit)
			ctx := context.Background()
			start, _ := heatSlot(t, svc, id)
			if r, err := svc.CheckDisk(ctx, folder); err != nil || r.StillN != 0 || len(r.Still) != 0 || r.StillLeft != tc.left {
				t.Fatalf("listed: %+v, %v", r, err)
			}
			res, err := svc.FixDisk(ctx, folder, DiskFix{LookAgain: []int64{heatFile(t, svc)}}, domain.System)
			if err != nil || res.LookAgain != 0 || res.Skipped != 1 {
				t.Fatalf("fix: %+v, %v", res, err)
			}
			if state, hasFile := heatSlot(t, svc, id); state != start || !hasFile {
				t.Fatalf("Heat went from %s to %s, file kept %v", start, state, hasFile)
			}
		})
	}
}

// A file that came back since the check is not looked for, and an emptied
// folder needs the owner's word that the drive is mounted.
func TestCheckDiskLookAgainNeedsFileGoneAndDrive(t *testing.T) {
	svc, lib, folder, heat, kept := missingThenLookAgain(t, "")
	ctx := context.Background()
	fix := DiskFix{LookAgain: []int64{heatFile(t, svc)}}
	place := filepath.Join(lib, "Heat (1995) {tmdb-949}", "heat.avi")
	if err := os.Rename(kept, place); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.CheckDisk(ctx, folder); err != nil || r.StillN != 0 || r.BackN != 1 {
		t.Fatalf("back: %+v, %v", r, err)
	}
	if res, err := svc.FixDisk(ctx, folder, fix, domain.System); err != nil || res.LookAgain != 0 || res.Skipped != 1 {
		t.Fatalf("back on disk: %+v, %v", res, err)
	}
	ents, err := os.ReadDir(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if err := os.RemoveAll(filepath.Join(lib, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.FixDisk(ctx, folder, fix, domain.System); !errors.Is(err, ErrNotMounted) {
		t.Fatalf("empty folder: %v", err)
	}
	if state, hasFile := heatSlot(t, svc, heat); state == "wanted" || !hasFile {
		t.Fatalf("Heat is %s, file kept %v", state, hasFile)
	}
	fix.Mounted = true
	if res, err := svc.FixDisk(ctx, folder, fix, domain.System); err != nil || res.LookAgain != 1 {
		t.Fatalf("confirmed: %+v, %v", res, err)
	}
}

// Music: tracks marked missing before stay on a rescan although look again is
// the default there, and the disk check frees exactly those.
func TestCheckDiskLooksAgainForTracks(t *testing.T) {
	svc, s, lf, slots := reconcileWorld(t)
	ctx := context.Background()
	rules := importer.DefaultFileRules()
	rules.LookAgainDeletedTracks = false
	if err := importer.SaveFileRules(ctx, s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	var files []string
	for i := 1; i <= 15; i++ {
		p := filepath.Join(lf.Path, "Reco Band", "Fifteen (2015)", fmt.Sprintf("%02d - Song Number %d.mp3", i, i))
		id3File(t, p, 100, [2]string{"TALB", "Fifteen"}, [2]string{"TRCK", fmt.Sprintf("%d/15", i)}, [2]string{"TIT2", fmt.Sprintf("Song Number %d", i)})
		files = append(files, p)
	}
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, p := range files[:3] {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Missing != 3 {
		t.Fatalf("%+v %v", r, err)
	}
	if err := importer.SaveFileRules(ctx, s, importer.DefaultFileRules(), domain.System); err != nil {
		t.Fatal(err)
	}
	wanted := func() (n int) {
		t.Helper()
		for _, sid := range slots["Fifteen"] {
			var state string
			if err := s.Read().QueryRow("SELECT state FROM slots WHERE id = ?", sid).Scan(&state); err != nil {
				t.Fatal(err)
			}
			if state == "wanted" {
				n++
			}
		}
		return n
	}
	if _, err := svc.Rescan(ctx, domain.System); err != nil || wanted() != 0 {
		t.Fatalf("a rescan made %d tracks wanted, %v", wanted(), err)
	}
	r, err := svc.CheckDisk(ctx, lf.ID)
	if err != nil || r.StillN != 3 {
		t.Fatalf("report: %+v, %v", r, err)
	}
	var ids []int64
	for _, e := range r.Still {
		ids = append(ids, e.FileID)
	}
	if res, err := svc.FixDisk(ctx, lf.ID, DiskFix{LookAgain: ids}, domain.System); err != nil || res.LookAgain != 3 || wanted() != 3 {
		t.Fatalf("fix: %+v, %v, %d wanted", res, err, wanted())
	}
	// Put back from a backup: the next rescan gives the tracks their files again.
	for i, p := range files[:3] {
		id3File(t, p, 100, [2]string{"TALB", "Fifteen"}, [2]string{"TRCK", fmt.Sprintf("%d/15", i+1)}, [2]string{"TIT2", fmt.Sprintf("Song Number %d", i+1)})
	}
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Back != 3 || wanted() != 0 {
		t.Fatalf("back: %+v, %v, %d still wanted", r, err, wanted())
	}
}

// A movie looked for again whose file is put back has it again after one rescan.
func TestLookAgainFileBackAfterOneRescan(t *testing.T) {
	svc, lib, folder, heat, kept := missingThenLookAgain(t, "")
	ctx := context.Background()
	if res, err := svc.FixDisk(ctx, folder, DiskFix{LookAgain: []int64{heatFile(t, svc)}}, domain.System); err != nil || res.LookAgain != 1 {
		t.Fatalf("fix: %+v, %v", res, err)
	}
	if err := os.Rename(kept, filepath.Join(lib, "Heat (1995) {tmdb-949}", "heat.avi")); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Back != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if state, hasFile := heatSlot(t, svc, heat); state == "wanted" || !hasFile {
		t.Fatalf("Heat is %s, file kept %v", state, hasFile)
	}
}

// A drive that dropped but left something behind, its files marked missing by
// hand: nothing is recorded present any more, yet looking for all of them
// again still needs the owner's word.
func TestCheckDiskLookAgainAllMarkedMissing(t *testing.T) {
	svc, lib, _ := lookAgainLibrary(t)
	ctx := context.Background()
	if err := importer.SaveFileRules(ctx, svc.Store, importer.DefaultFileRules(), domain.System); err != nil {
		t.Fatal(err)
	}
	var folder int64
	if err := svc.Store.Read().QueryRow("SELECT id FROM library_folders").Scan(&folder); err != nil {
		t.Fatal(err)
	}
	ents, err := os.ReadDir(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if err := os.RemoveAll(filepath.Join(lib, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(lib, ".placeholder"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := svc.CheckDisk(ctx, folder)
	if err != nil || !r.MostlyGone {
		t.Fatalf("report: %+v, %v", r, err)
	}
	var ids []int64
	for _, e := range r.Gone {
		ids = append(ids, e.FileID)
	}
	if res, err := svc.FixDisk(ctx, folder, DiskFix{Missing: ids, Mounted: true}, domain.System); err != nil || res.Missing != len(ids) {
		t.Fatalf("mark: %+v, %v", res, err)
	}
	if r, err = svc.CheckDisk(ctx, folder); err != nil || r.MostlyGone || !r.StillMostlyGone || r.StillN < 2 {
		t.Fatalf("report after: %+v, %v", r, err)
	}
	fix := DiskFix{LookAgain: []int64{r.Still[0].FileID}}
	if _, err := svc.FixDisk(ctx, folder, fix, domain.System); !errors.Is(err, ErrNotMounted) {
		t.Fatalf("unconfirmed: %v", err)
	}
	fix.Mounted = true
	if res, err := svc.FixDisk(ctx, folder, fix, domain.System); err != nil || res.LookAgain != 1 {
		t.Fatalf("confirmed: %+v, %v", res, err)
	}
}
