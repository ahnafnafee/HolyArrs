package shows

import (
	"context"
	"database/sql"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// #1990: each episode says how many its season lists and how many of them
// have a file, whatever days are in view.
func TestCalendarSeasonCounts(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var total int
	if err := s.Read().QueryRowContext(ctx, `SELECT count(*) FROM items WHERE title_id = ? AND kind = 'episode' AND dropped_at IS NULL AND json_extract(numbers, '$.season') = 2`, id).Scan(&total); err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)
	counts := func(wantHave int) {
		t.Helper()
		es, err := library.Calendar(ctx, s.Read(), from, from.AddDate(0, 0, 1), library.CalendarShows)
		if err != nil || len(es) != 1 {
			t.Fatalf("%+v %v", es, err)
		}
		if es[0].SeasonTotal != total || es[0].SeasonHave != wantHave || total < 2 {
			t.Fatalf("season total %d have %d, want %d and %d", es[0].SeasonTotal, es[0].SeasonHave, total, wantHave)
		}
	}
	counts(0)
	err = s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, version_id, relative_path, size, added_at, quality, languages, media_info, origin, placed_by, role, state, slot_ids)
			SELECT '2026-01-01T00:00:00Z', '{"kind":"system"}', '2026-01-01T00:00:00Z', '{"kind":"system"}', id, 'a.mkv', 1, '2026-01-01T00:00:00Z', '{}', '[]', '{}', 'imported', 'move', 'main', 'present', '[]'
			FROM versions WHERE title_id = ? AND is_main = 1`, id)
		if err != nil {
			return err
		}
		file, err := res.LastInsertId()
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE slots SET file_id = ? WHERE item_id = (SELECT id FROM items WHERE title_id = ? AND json_extract(numbers, '$.season') = 2 ORDER BY id DESC LIMIT 1)`, file, id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	counts(1)
	// Only the main Version counts, as on the show page: a file in another
	// Version alone does not fill the season.
	err = s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE versions SET is_main = 0 WHERE title_id = ?`, id); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main)
			SELECT created_at, created_by, updated_at, updated_by, title_id, '4K', pick_rules_id, library_folder_id, folder_name || ' 4K', 1 FROM versions WHERE title_id = ? LIMIT 1`, id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	counts(0)
}

// Counts follow the chosen episode order, leave out dropped episodes and
// keep specials apart.
func TestCalendarSeasonCountsOrderDroppedSpecials(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	entry := func() library.CalendarEntry {
		t.Helper()
		es, err := library.Calendar(ctx, s.Read(), from, from.AddDate(0, 0, 1), library.CalendarShows)
		if err != nil || len(es) != 1 {
			t.Fatalf("%+v %v", es, err)
		}
		return es[0]
	}
	before := entry().SeasonTotal
	var last int
	if err := s.Read().QueryRowContext(ctx, `SELECT max(json_extract(numbers, '$.episode')) FROM items WHERE title_id = ? AND kind = 'episode' AND json_extract(numbers, '$.season') = 2`, id).Scan(&last); err != nil {
		t.Fatal(err)
	}
	if got := entry().SeasonLast; got != last {
		t.Fatalf("season last %d, want %d", got, last)
	}
	// A dropped middle episode leaves the finale where it is.
	exec(`UPDATE items SET dropped_at = '2026-01-01T00:00:00Z' WHERE title_id = ? AND kind = 'episode' AND json_extract(numbers, '$.season') = 2 AND json_extract(numbers, '$.episode') = 2 AND name != 'Return'`, id)
	if e := entry(); e.SeasonLast != last || e.SeasonTotal != before-1 {
		t.Fatalf("after dropping episode 2: last %d total %d, want %d and %d", e.SeasonLast, e.SeasonTotal, last, before-1)
	}
	exec(`UPDATE items SET dropped_at = NULL WHERE title_id = ?`, id)
	exec(`UPDATE items SET dropped_at = '2026-01-01T00:00:00Z' WHERE title_id = ? AND name != 'Return' AND id = (SELECT max(id) FROM items WHERE title_id = ? AND json_extract(numbers, '$.season') = 2 AND name != 'Return')`, id, id)
	if got := entry().SeasonTotal; got != before-1 {
		t.Fatalf("dropped episode still counted: %d of %d", got, before)
	}
	// Every episode moved to season 7 by the chosen order, one by one.
	exec(`UPDATE items SET numbers = json_set(numbers, '$.alt_season', 7, '$.alt_episode', id) WHERE title_id = ?`, id)
	if e := entry(); *e.Season != 2 || e.SeasonTotal != before-1 {
		t.Fatalf("no order chosen, alt numbers ignored: %+v", e)
	}
	exec(`UPDATE titles SET episode_group_id = 'g1' WHERE id = ?`, id)
	var all int
	if err := s.Read().QueryRowContext(ctx, `SELECT count(*) FROM items WHERE title_id = ? AND kind = 'episode' AND dropped_at IS NULL`, id).Scan(&all); err != nil {
		t.Fatal(err)
	}
	if e := entry(); *e.Season != 7 || e.SeasonTotal != all {
		t.Fatalf("chosen order: season %d total %d, want 7 and %d", *e.Season, e.SeasonTotal, all)
	}
	exec(`UPDATE titles SET episode_group_id = NULL WHERE id = ?`, id)
	exec(`UPDATE items SET numbers = json_set(numbers, '$.season', 0, '$.episode', 99) WHERE title_id = ? AND name = 'Return'`, id)
	var specials int
	if err := s.Read().QueryRowContext(ctx, `SELECT count(*) FROM items WHERE title_id = ? AND dropped_at IS NULL AND json_extract(numbers, '$.season') = 0`, id).Scan(&specials); err != nil {
		t.Fatal(err)
	}
	if e := entry(); *e.Season != 0 || e.SeasonTotal != specials || specials >= all {
		t.Fatalf("specials: %+v", e)
	}
}
