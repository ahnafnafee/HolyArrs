package library

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// TestSeasonCountsQueryPlans verifies that standard-order calendar season
// counts use the items_episode partial index scoped to requested seasons and
// neither query falls back to per-row correlated version subqueries.
func TestSeasonCountsQueryPlans(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	explain := func(query, arg string) []string {
		t.Helper()
		rows, err := s.Read().QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+query, arg)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var plan []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, detail)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if len(plan) == 0 {
			t.Fatal("empty query plan")
		}
		return plan
	}

	stdPlan := explain(seasonCountsStandardSQL, `[[1,1],[1,2]]`)
	joinedStd := strings.Join(stdPlan, "\n")
	if !strings.Contains(joinedStd, "items_episode") {
		t.Fatalf("standard season counts did not use items_episode:\n%s", joinedStd)
	}
	if strings.Contains(joinedStd, "CORRELATED SCALAR SUBQUERY") {
		t.Fatalf("standard season counts used a correlated scalar subquery:\n%s", joinedStd)
	}

	altPlan := explain(seasonCountsAltOrderSQL, `[1,2]`)
	joinedAlt := strings.Join(altPlan, "\n")
	if strings.Contains(joinedAlt, "CORRELATED SCALAR SUBQUERY") {
		t.Fatalf("alt-order season counts used a correlated scalar subquery:\n%s", joinedAlt)
	}
	if !strings.Contains(joinedAlt, "items_title") {
		t.Fatalf("alt-order season counts did not use items_title:\n%s", joinedAlt)
	}
}

// TestAddSeasonCountsMixedOrderAndMainVersion checks that standard-order and
// alternate-order shows can be counted together in one call, dropped episodes
// are excluded, and only the main version's slot counts toward SeasonHave.
func TestAddSeasonCountsMixedOrderAndMainVersion(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()

	exec := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, q, args...)
			if err != nil {
				return err
			}
			id, _ = res.LastInsertId()
			return nil
		}); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return id
	}

	now := "2026-01-01T00:00:00Z"
	var pr int64
	if err := s.Read().QueryRowContext(ctx, `SELECT id FROM pick_rules ORDER BY id LIMIT 1`).Scan(&pr); err != nil {
		t.Fatal(err)
	}
	lf := exec(`INSERT INTO library_folders (created_at, created_by, updated_at, updated_by, kind, path, health, label) VALUES (?, '{}', ?, '{}', 'show', ?, 'ok', 'Shows')`, now, now, t.TempDir())
	stdID := exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, source_ids, people, genres, artwork, tags, why_added, state, keep_up_to_date) VALUES (?, '{}', ?, '{}', 'show', 'Standard Show', 'standard show', 'tmdb', '{}', '[]', '[]', '[]', '[]', 'by_hand', 'active', 1)`, now, now)
	altID := exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, source_ids, people, genres, artwork, tags, why_added, state, keep_up_to_date, episode_group_id) VALUES (?, '{}', ?, '{}', 'show', 'Alt Show', 'alt show', 'tmdb', '{}', '[]', '[]', '[]', '[]', 'by_hand', 'active', 1, 'grp1')`, now, now)

	stdMain := exec(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main, keep_up_to_date) VALUES (?, '{}', ?, '{}', ?, 'Main', ?, ?, 'Standard Show', 1, 1)`, now, now, stdID, pr, lf)
	stdAltVer := exec(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main, keep_up_to_date) VALUES (?, '{}', ?, '{}', ?, '4K', ?, ?, 'Standard Show 4K', 0, 1)`, now, now, stdID, pr, lf)
	altMain := exec(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main, keep_up_to_date) VALUES (?, '{}', ?, '{}', ?, 'Main', ?, ?, 'Alt Show', 1, 1)`, now, now, altID, pr, lf)

	// Standard show: season 1 (unrelated season), season 2 (3 active + 1 dropped).
	exec(`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, kind, numbers, source_ids, keep_up_to_date) VALUES (?, '{}', ?, '{}', ?, 'episode', '{"season":1,"episode":1}', '{}', 1)`, now, now, stdID)
	ep21 := exec(`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, kind, numbers, source_ids, keep_up_to_date) VALUES (?, '{}', ?, '{}', ?, 'episode', '{"season":2,"episode":1}', '{}', 1)`, now, now, stdID)
	ep22 := exec(`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, kind, numbers, source_ids, keep_up_to_date) VALUES (?, '{}', ?, '{}', ?, 'episode', '{"season":2,"episode":2}', '{}', 1)`, now, now, stdID)
	ep23 := exec(`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, kind, numbers, source_ids, keep_up_to_date) VALUES (?, '{}', ?, '{}', ?, 'episode', '{"season":2,"episode":5}', '{}', 1)`, now, now, stdID)
	exec(`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, kind, numbers, source_ids, keep_up_to_date, dropped_at) VALUES (?, '{}', ?, '{}', ?, 'episode', '{"season":2,"episode":6}', '{}', 1, ?)`, now, now, stdID, now)

	// ep21 owned on main version (in_library); ep22 owned only on non-main version; ep23 better_wanted on main version.
	exec(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state) VALUES (?, '{}', ?, '{}', ?, ?, 'in_library')`, now, now, ep21, stdMain)
	exec(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state) VALUES (?, '{}', ?, '{}', ?, ?, 'wanted')`, now, now, ep22, stdMain)
	exec(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state) VALUES (?, '{}', ?, '{}', ?, ?, 'in_library')`, now, now, ep22, stdAltVer)
	exec(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state) VALUES (?, '{}', ?, '{}', ?, ?, 'better_wanted')`, now, now, ep23, stdMain)

	// Alt-order show: two episodes remapped to alt_season 7 (alt_episode 1 and 4).
	a1 := exec(`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, kind, numbers, source_ids, keep_up_to_date) VALUES (?, '{}', ?, '{}', ?, 'episode', '{"season":1,"episode":1,"alt_season":7,"alt_episode":1}', '{}', 1)`, now, now, altID)
	a2 := exec(`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, kind, numbers, source_ids, keep_up_to_date) VALUES (?, '{}', ?, '{}', ?, 'episode', '{"season":2,"episode":1,"alt_season":7,"alt_episode":4}', '{}', 1)`, now, now, altID)
	exec(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state) VALUES (?, '{}', ?, '{}', ?, ?, 'in_library')`, now, now, a1, altMain)
	exec(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state) VALUES (?, '{}', ?, '{}', ?, ?, 'wanted')`, now, now, a2, altMain)

	s2, s7 := 2, 7
	grp := "grp1"
	es := []CalendarEntry{
		{TitleID: stdID, Season: &s2},
		{TitleID: stdID, Season: &s2},
		{TitleID: altID, Season: &s7},
		{TitleID: stdID, Season: nil},
	}
	shows := map[int64]mediafiles.Title{
		stdID: {ID: stdID},
		altID: {ID: altID, EpisodeGroupID: &grp},
	}

	if err := addSeasonCounts(ctx, s.Read(), es, shows); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if es[i].SeasonTotal != 3 || es[i].SeasonHave != 2 || es[i].SeasonLast != 5 {
			t.Fatalf("std entry %d: got total=%d have=%d last=%d, want 3/2/5", i, es[i].SeasonTotal, es[i].SeasonHave, es[i].SeasonLast)
		}
	}
	if es[2].SeasonTotal != 2 || es[2].SeasonHave != 1 || es[2].SeasonLast != 4 {
		t.Fatalf("alt entry: got total=%d have=%d last=%d, want 2/1/4", es[2].SeasonTotal, es[2].SeasonHave, es[2].SeasonLast)
	}
	if es[3].SeasonTotal != 0 || es[3].SeasonHave != 0 || es[3].SeasonLast != 0 {
		t.Fatalf("nil-season entry: got %d/%d/%d, want 0/0/0", es[3].SeasonTotal, es[3].SeasonHave, es[3].SeasonLast)
	}
}
