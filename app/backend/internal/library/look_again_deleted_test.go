package library

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// lookAgainLibrary adopts Dune and Heat with "look for it again" on for
// movies, and returns Heat's title.
func lookAgainLibrary(t *testing.T) (*Service, string, int64) {
	t.Helper()
	s := open(t)
	lf := addFolder(t, s)
	adoptTree(t, lf.Path)
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	ctx := context.Background()
	res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Dune - Part Two (2024)", TMDB: "693134"}, {Folder: "Heat (1995) {tmdb-949}", TMDB: "949"}}, domain.System)
	if err != nil || res[1].TitleID == 0 {
		t.Fatalf("%+v %v", res, err)
	}
	rules := importer.DefaultFileRules()
	rules.LookAgainDeletedMovies = true
	if err := importer.SaveFileRules(ctx, s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	return svc, lf.Path, res[1].TitleID
}

// heatSlot reads the state of Heat's Slot and whether it still has a File.
func heatSlot(t *testing.T, svc *Service, heat int64) (state string, hasFile bool) {
	t.Helper()
	var file *int64
	if err := svc.Store.Read().QueryRow("SELECT s.state, s.file_id FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = ?", heat).Scan(&state, &file); err != nil {
		t.Fatal(err)
	}
	return state, file != nil
}

// A movie whose file a rescan finds deleted from disk is wanted again; its
// File stays as a note marked missing, so it can come back.
func TestRescanLooksAgainForDeletedMovie(t *testing.T) {
	svc, lib, heat := lookAgainLibrary(t)
	ctx := context.Background()
	if state, _ := heatSlot(t, svc, heat); state != "in_library" && state != "better_wanted" {
		t.Fatalf("Heat starts %s", state)
	}
	if err := os.Remove(filepath.Join(lib, "Heat (1995) {tmdb-949}", "heat.avi")); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Missing != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if state, hasFile := heatSlot(t, svc, heat); state != "wanted" || hasFile {
		t.Fatalf("Heat is %s, file kept %v", state, hasFile)
	}
	var origin, reason, fstate string
	_ = svc.Store.Read().QueryRow("SELECT origin, leftover_reason, state FROM files WHERE relative_path LIKE 'Heat%'").Scan(&origin, &reason, &fstate)
	if origin != "found" || reason != "missing_from_disk" || fstate != "missing" {
		t.Fatalf("Heat's file is %s, %s, %s", origin, reason, fstate)
	}
	var dune string
	_ = svc.Store.Read().QueryRow("SELECT s.state FROM slots s JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id WHERE t.name LIKE 'Dune%'").Scan(&dune)
	if dune != "in_library" {
		t.Fatalf("Dune, still on disk, is %s", dune)
	}
}

// A protected copy, and a movie no longer kept up to date, keep their File and
// their state.
func TestLookAgainLeavesProtectedAndUnkept(t *testing.T) {
	for _, tc := range []struct{ name, edit string }{
		{"protected", "UPDATE files SET protected = 1 WHERE relative_path LIKE 'Heat%'"},
		{"not kept", "UPDATE items SET keep_up_to_date = 0 WHERE title_id = (SELECT id FROM titles WHERE name = 'Heat')"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, lib, heat := lookAgainLibrary(t)
			ctx := context.Background()
			start, _ := heatSlot(t, svc, heat)
			if err := svc.Store.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(tc.edit); return err }); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(lib, "Heat (1995) {tmdb-949}", "heat.avi")); err != nil {
				t.Fatal(err)
			}
			if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Missing != 1 {
				t.Fatalf("%+v %v", r, err)
			}
			if state, hasFile := heatSlot(t, svc, heat); state != start || !hasFile {
				t.Fatalf("Heat went from %s to %s, file kept %v", start, state, hasFile)
			}
		})
	}
}

// When every known file of a Library folder is gone at once, the guard marks
// nothing missing, so nothing is looked for again.
func TestLookAgainHeldByMassGoneGuard(t *testing.T) {
	svc, lib, heat := lookAgainLibrary(t)
	ctx := context.Background()
	start, _ := heatSlot(t, svc, heat)
	if err := os.RemoveAll(filepath.Join(lib, "Dune - Part Two (2024)")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(lib, "Heat (1995) {tmdb-949}", "heat.avi")); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.Rescan(ctx, domain.System); err != nil || r.Missing != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if state, hasFile := heatSlot(t, svc, heat); state != start || !hasFile {
		t.Fatalf("Heat went from %s to %s, file kept %v", start, state, hasFile)
	}
}

// Stop looking and look again are one choice: never both on for a kind.
func TestFileRulesRefuseStopAndLookAgain(t *testing.T) {
	s := open(t)
	rules := importer.DefaultFileRules()
	rules.UnkeepDeletedEpisodes, rules.LookAgainDeletedEpisodes = true, true
	if err := importer.SaveFileRules(context.Background(), s, rules, domain.System); !errors.Is(err, importer.ErrDeleted) {
		t.Fatalf("saved both: %v", err)
	}
	rules.LookAgainDeletedEpisodes, rules.LookAgainDeletedMovies = false, true
	if err := importer.SaveFileRules(context.Background(), s, rules, domain.System); err != nil {
		t.Fatalf("stop for episodes, look again for movies: %v", err)
	}
	got, err := importer.ReadFileRules(context.Background(), s.Read())
	if err != nil || !got.UnkeepDeletedEpisodes || !got.LookAgainDeletedMovies || got.LookAgainDeletedEpisodes || got.UnkeepDeletedMovies {
		t.Fatalf("read back %+v %v", got, err)
	}
}
