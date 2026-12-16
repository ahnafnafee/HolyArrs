package library

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func racingRescan(t *testing.T, stage string, setup func(root string), during func(s *database.Store, root string)) (*database.Store, RescanResult) {
	dir := t.TempDir()
	root := filepath.Join(dir, "movies")
	s, err := database.Open(filepath.Join(dir, "db"), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	seedMoviesForRescanLockTest(t, s, root, 3)
	setup(root)
	done := false
	svc := &Service{Store: s, rescanPaused: func(st string) {
		if st == stage && !done {
			done = true
			during(s, root)
		}
	}}
	res, err := svc.Rescan(context.Background(), domain.Actor{Kind: "system"})
	if err != nil {
		t.Fatalf("rescan: %v", err)
	}
	if !done {
		t.Fatal("hook not reached")
	}
	return s, res
}

func raceExec(t *testing.T, s *database.Store, q string, a ...any) {
	if err := s.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q, a...); return err }); err != nil {
		t.Fatal(err)
	}
}

func raceString(t *testing.T, s *database.Store, q string) string {
	var v string
	if err := s.Read().QueryRowContext(context.Background(), q).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

const m2 = "Movie 002 (2024)/Movie 002 (2024).mkv"

func rm2(root string) { _ = os.Remove(filepath.Join(root, filepath.FromSlash(m2))) }
func cut1(root string) {
	_ = os.WriteFile(filepath.Join(root, "Movie 001 (2024)", "Cut.mkv"), []byte("cut"), 0o644)
}

func newFolder(t *testing.T, s *database.Store, root string) {
	raceExec(t, s, `INSERT INTO library_folders (id, kind, label, path, created_at, created_by, updated_at, updated_by) SELECT 99, kind, 'Other', ?, created_at, created_by, updated_at, updated_by FROM library_folders LIMIT 1`, root+"-other")
}

// A title moved to another Library folder while unlocked.
func TestRescanRaceMovedDuringStat(t *testing.T) {
	s, res := racingRescan(t, "changes", rm2, func(s *database.Store, root string) {
		// moved: Movie 002 was seen absent mid-move, the move then finished
		newFolder(t, s, root)
		raceExec(t, s, "UPDATE versions SET library_folder_id = 99 WHERE id = (SELECT version_id FROM files WHERE relative_path = ?)", m2)
	})
	if st := raceString(t, s, "SELECT state FROM files WHERE relative_path = '"+m2+"'"); st != "present" || res.Missing != 0 {
		t.Errorf("moved title marked %s, %+v", st, res)
	}
}

// A title removed with its files kept, then deleted from disk, while unlocked.
func TestRescanRaceRemovedDuringStat(t *testing.T) {
	s, res := racingRescan(t, "changes", rm2, func(s *database.Store, root string) {
		raceExec(t, s, "UPDATE titles SET state = 'removed' WHERE name = 'Movie 002 (2024)'")
	})
	if res.Missing != 0 {
		t.Errorf("removed title's file marked %s, %+v", raceString(t, s, "SELECT state FROM files WHERE relative_path = '"+m2+"'"), res)
	}
}

func TestRescanRaceRemovedDuringWalk(t *testing.T) {
	_, res := racingRescan(t, "found", cut1, func(s *database.Store, root string) {
		raceExec(t, s, "UPDATE titles SET state = 'removed' WHERE name = 'Movie 001 (2024)'")
	})
	if res.Found != 0 {
		t.Errorf("found recorded on a removed title: %+v", res)
	}
}

func TestRescanRaceMovedDuringWalk(t *testing.T) {
	_, res := racingRescan(t, "found", cut1, func(s *database.Store, root string) {
		newFolder(t, s, root)
		raceExec(t, s, "UPDATE versions SET library_folder_id = 99 WHERE folder_name = 'Movie 001 (2024)'")
	})
	if res.Found != 0 {
		t.Errorf("found recorded from the old folder after a move: %+v", res)
	}
}

// New facts written (an import over the same row, an edition confirmed) while unlocked.
func TestRescanRaceFactsChangedDuringInspect(t *testing.T) {
	s, _ := racingRescan(t, "changes", func(string) {}, func(s *database.Store, root string) {
		raceExec(t, s, `UPDATE files SET media_info = '{"edition":"Extended","edition_source":"person"}' WHERE relative_path = ?`, m2)
	})
	if v := raceString(t, s, "SELECT coalesce(json_extract(media_info,'$.edition'),'') FROM files WHERE relative_path = '"+m2+"'"); v != "Extended" {
		t.Errorf("confirmed edition lost: %q", v)
	}
}

// More files than one lock window all come back, and a dropped share (every file gone) marks none missing.
func TestRescanBatchesWritesAndKeepsMassGoneGuard(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "movies")
	s, err := database.Open(filepath.Join(dir, "db"), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	n := rescanBatch*2 + 17
	seedMoviesForRescanLockTest(t, s, root, n)
	raceExec(t, s, "UPDATE files SET state = 'missing'")
	svc := &Service{Store: s}
	res, err := svc.Rescan(context.Background(), domain.Actor{Kind: "system"})
	if err != nil || res.Back != n || res.Missing != 0 {
		t.Fatalf("back: %+v %v", res, err)
	}
	if c := raceString(t, s, "SELECT count(*) FROM files WHERE state = 'missing'"); c != "0" {
		t.Fatalf("%s still missing", c)
	}
	// Every file gone, the folder itself not empty (a share half mounted).
	for i := 1; i <= n; i++ {
		_ = os.Remove(filepath.Join(root, fmt.Sprintf("Movie %03d (2024)", i), fmt.Sprintf("Movie %03d (2024).mkv", i)))
	}
	res, err = svc.Rescan(context.Background(), domain.Actor{Kind: "system"})
	if err != nil || res.Missing != 0 || res.Unreachable != 1 {
		t.Fatalf("mass gone: %+v %v", res, err)
	}
	if c := raceString(t, s, "SELECT count(*) FROM files WHERE state = 'missing'"); c != "0" {
		t.Fatalf("%s marked missing on a dropped share", c)
	}
}

// A file found again gets its header facts read in the same rescan.
func TestRescanReadsFactsOfAFileFoundAgain(t *testing.T) {
	s, res := racingRescan(t, "changes", func(string) {}, func(*database.Store, string) {})
	_ = res
	raceExec(t, s, "UPDATE files SET state = 'missing', media_info = '{}' WHERE relative_path = ?", m2)
	res, err := (&Service{Store: s}).Rescan(context.Background(), domain.Actor{Kind: "system"})
	if err != nil || res.Back != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if v := raceString(t, s, "SELECT coalesce(json_extract(media_info,'$.inspection_size'),'none') FROM files WHERE relative_path = '"+m2+"'"); v == "none" {
		t.Error("facts of the file found again were not read")
	}
}
