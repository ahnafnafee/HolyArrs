package main

import (
	"database/sql"
	"net/http"
	"net/url"
	"os"
	"sort"
	"testing"
	"time"
)

// TestMovieGridPagingBench seeds 42,223 movies with SQL only (no media files,
// so it runs on Windows too) and times the first page, the next pages and a
// letter jump. Set HOLYARRS_MOVIE_GRID_BENCH=1.
func TestMovieGridPagingBench(t *testing.T) {
	if os.Getenv("HOLYARRS_MOVIE_GRID_BENCH") != "1" {
		t.Skip("set HOLYARRS_MOVIE_GRID_BENCH=1")
	}
	srv, store, _ := setup(t)
	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 42223)
			INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, aliases, source_ids, metadata_source, keep_up_to_date, new_parts_policy, release_gate, music_types, why_added, artwork, status, state, refreshed_at)
			SELECT '2026-01-01T00:00:00Z', '{"kind":"system"}', '2026-01-01T00:00:00Z', '{"kind":"system"}', 'movie', 'Bench Movie ' || printf('%05d', (i*7919) % 42223), 'Bench Movie ' || i, 1950 + i % 75, '[]', '{}', 'tmdb', 1, 'all', 'released', '[]', 'by_hand', '[]', 'released', 'active', '2026-01-01T00:00:00Z' FROM n`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	median := func(name, path string) {
		var times []time.Duration
		for range 5 {
			start := time.Now()
			do(t, "GET", srv.URL+path, "", 200)
			times = append(times, time.Since(start))
		}
		sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
		t.Logf("%s: median %v (runs %v)", name, times[2], times)
	}
	var page struct{ View string }
	base := "/api/v1/library/grid?kind=movie&sort=name"
	decodeJSON(t, do(t, "GET", srv.URL+base, "", 200), &page)
	median("first page", base)
	median("next page", base+"&offset=96&view="+url.QueryEscape(page.View))
	median("deep page", base+"&offset=30000&view="+url.QueryEscape(page.View))
	median("letter jump", base+"&letter=B")
	median("facets", "/api/v1/library/grid?kind=movie&mode=facets")
	_ = http.StatusOK
}
