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
)

type renameCountingReader struct {
	Reader
	queries int
}

func (c *renameCountingReader) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	c.queries++
	return c.Reader.QueryContext(ctx, query, args...)
}

func (c *renameCountingReader) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	c.queries++
	return c.Reader.QueryRowContext(ctx, query, args...)
}

func seedShowRenameEpisodes(t *testing.T, s *database.Store, root string, count int) int64 {
	t.Helper()
	var titleID int64
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		now := database.FormatTime(time.Now().UTC())
		var pickID int64
		if err := tx.QueryRow(`SELECT id FROM pick_rules LIMIT 1`).Scan(&pickID); err != nil {
			return err
		}
		lf, err := tx.Exec(`INSERT INTO library_folders (kind, label, path, created_at, created_by, updated_at, updated_by) VALUES ('show', 'TV', ?, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, root, now, now)
		if err != nil {
			return err
		}
		folderID, _ := lf.LastInsertId()
		tr, err := tx.Exec(`INSERT INTO titles (kind, name, sort_name, year, state, metadata_source, why_added, new_parts_policy, pack_window, status, source_ids, aliases, genres, people, created_at, created_by, updated_at, updated_by)
			VALUES ('show', 'Example Show', 'example show', 2022, 'active', 'tmdb', 'by_hand', 'all', 0, 'running', '{}', '[]', '[]', '[]', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, now, now)
		if err != nil {
			return err
		}
		titleID, _ = tr.LastInsertId()
		vr, err := tx.Exec(`INSERT INTO versions (title_id, label, is_main, four_k, pick_rules_id, library_folder_id, folder_name, shared_folder, created_at, created_by, updated_at, updated_by)
			VALUES (?, 'Main', 1, 0, ?, ?, 'Example Show (2022)', 0, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, titleID, pickID, folderID, now, now)
		if err != nil {
			return err
		}
		verID, _ := vr.LastInsertId()
		sr, err := tx.Exec(`INSERT INTO parts (title_id, kind, number, name, keep_up_to_date, source_ids, pressings, created_at, created_by, updated_at, updated_by)
			VALUES (?, 'season', 1, 'Season 1', 1, '{}', '[]', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, titleID, now, now)
		if err != nil {
			return err
		}
		partID, _ := sr.LastInsertId()

		seasonDir := filepath.Join(root, "Example Show (2022)", "Season 01")
		if err := os.MkdirAll(seasonDir, 0o755); err != nil {
			return err
		}
		for ep := 1; ep <= count; ep++ {
			ir, err := tx.Exec(`INSERT INTO items (title_id, part_id, kind, name, numbers, keep_up_to_date, source_ids, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, 'episode', ?, ?, 1, '{}', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`,
				titleID, partID, fmt.Sprintf("Episode %02d", ep), fmt.Sprintf(`{"season":1,"episode":%d}`, ep), now, now)
			if err != nil {
				return err
			}
			itemID, _ := ir.LastInsertId()
			slr, err := tx.Exec(`INSERT INTO slots (item_id, version_id, state, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, 'in_library', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`, itemID, verID, now, now)
			if err != nil {
				return err
			}
			slotID, _ := slr.LastInsertId()
			rel := fmt.Sprintf("Example Show (2022)/Season 01/old-%02d.mkv", ep)
			if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte("x"), 0o644); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO files (version_id, relative_path, size, role, state, origin, placed_by, slot_ids, media_info, added_at, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, 1, 'main', 'present', 'imported', 'move', ?, '{}', ?, ?, '{"kind":"system"}', ?, '{"kind":"system"}')`,
				verID, rel, fmt.Sprintf("[%d]", slotID), now, now, now); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return titleID
}

func TestPlanRenameQueryCountIsConstantAcrossEpisodes(t *testing.T) {
	t.Parallel()

	run := func(count int) (int, int) {
		dir := t.TempDir()
		root := filepath.Join(dir, "tv")
		s, err := database.Open(filepath.Join(dir, "db"), database.Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		seedShowRenameEpisodes(t, s, root, count)

		cr := &renameCountingReader{Reader: s.Read()}
		steps, err := PlanRename(context.Background(), cr, nil)
		if err != nil {
			t.Fatal(err)
		}
		return len(steps), cr.queries
	}

	steps2, q2 := run(2)
	steps20, q20 := run(20)
	if steps2 != 2 || steps20 != 20 {
		t.Fatalf("steps: 2->%d, 20->%d; want 2 and 20", steps2, steps20)
	}
	if q20 != q2 {
		t.Fatalf("PlanRename query count grew with episode count: 2 episodes=%d, 20 episodes=%d", q2, q20)
	}
	if q20 > 10 {
		t.Fatalf("PlanRename ran %d queries for 20 episodes, want <= 10", q20)
	}
}
