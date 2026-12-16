package library

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func explainRenamePlan(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	rows, err := db.Query("EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN failed for %q: %v", query, err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

func TestRenameShowFolderBatchQueryPlans(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db := s.Read()

	cases := []struct {
		name      string
		query     string
		wantIndex string
		forbid    string
	}{
		{
			name:      "show_folders_found_batch",
			query:     mediafiles.ShowFoldersFoundBatchSQL,
			wantIndex: "sqlite_autoindex_files_1",
			forbid:    "SCAN files",
		},
		{
			name:      "show_folders_pending_batch",
			query:     mediafiles.ShowFoldersPendingBatchSQL,
			wantIndex: "rename_steps_pending",
			forbid:    "SCAN f",
		},
		{
			name:      "open_subtitle_saves_batch",
			query:     openSubtitleSavesBatchSQL,
			wantIndex: "INTEGER PRIMARY KEY",
			forbid:    "SCAN f",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := explainRenamePlan(t, db, tc.query, `[1,2,3]`)
			if !strings.Contains(plan, tc.wantIndex) {
				t.Fatalf("expected %q in plan, got:\n%s", tc.wantIndex, plan)
			}
			if strings.Contains(plan, tc.forbid) {
				t.Fatalf("unexpected %q in plan:\n%s", tc.forbid, plan)
			}
		})
	}
}

func seedMovingMoviesAndShows(t *testing.T, s *database.Store, movieRoot, showRoot string, count int) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		now := database.FormatTime(time.Now().UTC())
		var pickID int64
		if err := tx.QueryRow(`SELECT id FROM pick_rules LIMIT 1`).Scan(&pickID); err != nil {
			return err
		}
		mlf, err := tx.Exec(`INSERT INTO library_folders (kind, label, path, created_at, created_by, updated_at, updated_by) VALUES ('movie', 'Movies', ?, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, movieRoot, now, now)
		if err != nil {
			return err
		}
		movieFolderID, _ := mlf.LastInsertId()
		slf, err := tx.Exec(`INSERT INTO library_folders (kind, label, path, created_at, created_by, updated_at, updated_by) VALUES ('show', 'TV', ?, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, showRoot, now, now)
		if err != nil {
			return err
		}
		showFolderID, _ := slf.LastInsertId()

		for i := 1; i <= count; i++ {
			// Moving movie (folder name differs from default "{Title} ({Year})").
			mName := fmt.Sprintf("Movie %02d", i)
			oldMovieDir := fmt.Sprintf("old-movie-%02d", i)
			tr, err := tx.Exec(`INSERT INTO titles (kind, name, sort_name, year, state, metadata_source, why_added, new_parts_policy, pack_window, status, source_ids, aliases, genres, people, created_at, created_by, updated_at, updated_by)
				VALUES ('movie', ?, ?, 2022, 'active', 'tmdb', 'by_hand', 'all', 0, 'released', '{}', '[]', '[]', '[]', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, mName, strings.ToLower(mName), now, now)
			if err != nil {
				return err
			}
			mTID, _ := tr.LastInsertId()
			vr, err := tx.Exec(`INSERT INTO versions (title_id, label, is_main, four_k, pick_rules_id, library_folder_id, folder_name, shared_folder, created_at, created_by, updated_at, updated_by)
				VALUES (?, 'Main', 1, 0, ?, ?, ?, 0, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, mTID, pickID, movieFolderID, oldMovieDir, now, now)
			if err != nil {
				return err
			}
			mVID, _ := vr.LastInsertId()
			mRel := fmt.Sprintf("%s/old-%02d.mkv", oldMovieDir, i)
			if err := os.MkdirAll(filepath.Join(movieRoot, oldMovieDir), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(movieRoot, filepath.FromSlash(mRel)), []byte("x"), 0o644); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO files (version_id, relative_path, size, role, state, origin, placed_by, slot_ids, media_info, added_at, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, 1, 'main', 'present', 'imported', 'move', '[]', '{}', ?, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`,
				mVID, mRel, now, now, now); err != nil {
				return err
			}

			// Moving show (folder name differs from default "{Title} ({Year})").
			sName := fmt.Sprintf("Show %02d", i)
			oldShowDir := fmt.Sprintf("old-show-%02d", i)
			str, err := tx.Exec(`INSERT INTO titles (kind, name, sort_name, year, state, metadata_source, why_added, new_parts_policy, pack_window, status, source_ids, aliases, genres, people, created_at, created_by, updated_at, updated_by)
				VALUES ('show', ?, ?, 2022, 'active', 'tmdb', 'by_hand', 'all', 0, 'running', '{}', '[]', '[]', '[]', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, sName, strings.ToLower(sName), now, now)
			if err != nil {
				return err
			}
			sTID, _ := str.LastInsertId()
			svr, err := tx.Exec(`INSERT INTO versions (title_id, label, is_main, four_k, pick_rules_id, library_folder_id, folder_name, shared_folder, created_at, created_by, updated_at, updated_by)
				VALUES (?, 'Main', 1, 0, ?, ?, ?, 0, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, sTID, pickID, showFolderID, oldShowDir, now, now)
			if err != nil {
				return err
			}
			sVID, _ := svr.LastInsertId()
			pr, err := tx.Exec(`INSERT INTO parts (title_id, kind, number, name, keep_up_to_date, source_ids, pressings, created_at, created_by, updated_at, updated_by)
				VALUES (?, 'season', 1, 'Season 1', 1, '{}', '[]', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, sTID, now, now)
			if err != nil {
				return err
			}
			partID, _ := pr.LastInsertId()
			ir, err := tx.Exec(`INSERT INTO items (title_id, part_id, kind, name, numbers, keep_up_to_date, source_ids, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, 'episode', 'Episode 01', '{"season":1,"episode":1}', 1, '{}', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, sTID, partID, now, now)
			if err != nil {
				return err
			}
			itemID, _ := ir.LastInsertId()
			slr, err := tx.Exec(`INSERT INTO slots (item_id, version_id, state, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, 'in_library', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, itemID, sVID, now, now)
			if err != nil {
				return err
			}
			slotID, _ := slr.LastInsertId()
			sRel := fmt.Sprintf("%s/Season 01/old.mkv", oldShowDir)
			if err := os.MkdirAll(filepath.Join(showRoot, oldShowDir, "Season 01"), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(showRoot, filepath.FromSlash(sRel)), []byte("x"), 0o644); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO files (version_id, relative_path, size, role, state, origin, placed_by, slot_ids, media_info, added_at, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, 1, 'main', 'present', 'imported', 'move', ?, '{}', ?, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`,
				sVID, sRel, fmt.Sprintf("[%d]", slotID), now, now, now); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPlanRenameConstantQueriesAcrossMoviesAndShowFolders(t *testing.T) {
	measure := func(count int) (int, int) {
		s, err := database.Open(t.TempDir(), database.Options{})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		seedMovingMoviesAndShows(t, s, t.TempDir(), t.TempDir(), count)
		cr := &renameCountingReader{Reader: s.Read()}
		steps, err := PlanRenameWith(context.Background(), cr, nil, true)
		if err != nil {
			t.Fatal(err)
		}
		return cr.queries, len(steps)
	}

	qSmall, stepsSmall := measure(3)
	qLarge, stepsLarge := measure(25)
	if stepsSmall < 6 || stepsLarge < 50 {
		t.Fatalf("expected planned steps for both movies and shows, got small=%d large=%d", stepsSmall, stepsLarge)
	}
	if qSmall != qLarge {
		t.Fatalf("rename preview query count grew with title count: 3 titles -> %d queries, 25 titles -> %d queries", qSmall, qLarge)
	}
}
