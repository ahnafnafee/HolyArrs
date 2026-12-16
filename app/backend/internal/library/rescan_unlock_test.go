package library

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func seedMoviesForRescanLockTest(t *testing.T, s *database.Store, root string, count int) int64 {
	t.Helper()
	var folderID int64
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		now := database.FormatTime(time.Now().UTC())
		var pickID int64
		if err := tx.QueryRow(`SELECT id FROM pick_rules LIMIT 1`).Scan(&pickID); err != nil {
			return err
		}
		lf, err := tx.Exec(`INSERT INTO library_folders (kind, label, path, created_at, created_by, updated_at, updated_by) VALUES ('movie', 'Movies', ?, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, root, now, now)
		if err != nil {
			return err
		}
		folderID, _ = lf.LastInsertId()
		for i := 1; i <= count; i++ {
			name := fmt.Sprintf("Movie %03d (2024)", i)
			tr, err := tx.Exec(`INSERT INTO titles (kind, name, sort_name, year, state, metadata_source, why_added, new_parts_policy, pack_window, status, source_ids, aliases, genres, people, created_at, created_by, updated_at, updated_by)
				VALUES ('movie', ?, ?, 2024, 'active', 'tmdb', 'by_hand', 'all', 0, 'released', ?, '[]', '[]', '[]', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`,
				name, fmt.Sprintf("movie %03d", i), fmt.Sprintf(`{"tmdb":"%d"}`, 70000+i), now, now)
			if err != nil {
				return err
			}
			tid, _ := tr.LastInsertId()
			vr, err := tx.Exec(`INSERT INTO versions (title_id, label, is_main, four_k, pick_rules_id, library_folder_id, folder_name, shared_folder, created_at, created_by, updated_at, updated_by)
				VALUES (?, 'Main', 1, 0, ?, ?, ?, 0, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, tid, pickID, folderID, name, now, now)
			if err != nil {
				return err
			}
			vid, _ := vr.LastInsertId()
			dir := filepath.Join(root, name)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			rel := name + "/" + name + ".mkv"
			if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte("video"), 0o644); err != nil {
				return err
			}
			ir, err := tx.Exec(`INSERT INTO items (title_id, kind, keep_up_to_date, source_ids, created_at, created_by, updated_at, updated_by)
				VALUES (?, 'movie', 1, '{}', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, tid, now, now)
			if err != nil {
				return err
			}
			iid, _ := ir.LastInsertId()
			fr, err := tx.Exec(`INSERT INTO files (version_id, relative_path, size, role, state, origin, placed_by, slot_ids, media_info, added_at, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, 5, 'main', 'present', 'imported', 'move', '[]', '{}', ?, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, vid, rel, now, now, now)
			if err != nil {
				return err
			}
			fid, _ := fr.LastInsertId()
			if _, err := tx.Exec(`INSERT INTO slots (item_id, version_id, state, file_id, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, 'in_library', ?, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, iid, vid, fid, now, now); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return folderID
}

func TestRescanAllowsConcurrentFileLockInsideSingleFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := filepath.Join(dir, "movies")
	s, err := database.Open(filepath.Join(dir, "db"), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	seedMoviesForRescanLockTest(t, s, root, 150)

	// Add one unknown video in Movie 001's folder to exercise movieFolderVideos
	// and Phase 4 found-file recording too.
	extra := filepath.Join(root, "Movie 001 (2024)", "Movie 001 (2024) - Director Cut.mkv")
	if err := os.WriteFile(extra, []byte("extra-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Remove Movie 002's file to exercise Phase 3 missing-file re-verification.
	if err := os.Remove(filepath.Join(root, "Movie 002 (2024)", "Movie 002 (2024).mkv")); err != nil {
		t.Fatal(err)
	}

	svc := &Service{Store: s}
	done := make(chan error, 1)
	var res RescanResult
	go func() {
		var err error
		res, err = svc.Rescan(context.Background(), domain.Actor{Kind: "system"})
		done <- err
	}()

	// Repeatedly acquire LockFilesCtx while Rescan is running on the single
	// folder; every acquisition must succeed quickly without waiting for the
	// entire folder scan.
	acquisitions := 0
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Rescan failed: %v", err)
			}
			if res.Folders != 1 || res.Missing != 1 || res.Found != 1 {
				t.Fatalf("unexpected rescan result: %+v (want Folders=1 Missing=1 Found=1)", res)
			}
			if acquisitions == 0 {
				t.Fatal("expected at least one LockFilesCtx acquisition during Rescan")
			}
			return
		default:
			lctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			unlock, err := s.LockFilesCtx(lctx)
			cancel()
			if err != nil {
				t.Fatalf("LockFilesCtx blocked during single-folder Rescan: %v", err)
			}
			acquisitions++
			unlock()
			time.Sleep(2 * time.Millisecond)
		}
	}
}

func TestMovieFolderVideosSkipsSecondWalkBelowCap(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	folder := "Some Movie (2024)"
	dir := filepath.Join(root, folder)
	if err := os.MkdirAll(filepath.Join(dir, "Extras"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"Some Movie (2024).mkv",
		filepath.Join("Extras", "Trailer.mkv"),
	} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("v"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	vids := movieFolderVideos(root, folder)
	if len(vids) != 2 {
		t.Fatalf("got %d videos, want 2: %+v", len(vids), vids)
	}
}
