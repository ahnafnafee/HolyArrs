package mediaservers

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func playbackExplainPlan(t *testing.T, w *world, query string, args ...any) string {
	t.Helper()
	rows, err := w.s.Read().QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN %q: %v", query, err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

func seedPlaybackLibraryRows(t *testing.T, w *world, server1, server2 int64) {
	t.Helper()
	ctx := t.Context()
	type seedRow struct {
		serverID int64
		session  string
		account  string
		item     string
		title    string
		person   string
		watchMS  int64
		started  string
		ended    any
		library  string
	}
	var rows []seedRow
	libs := []string{"Movies", "TV Shows", "4K Movies", ""}
	for i := 0; i < 40; i++ {
		srv := server1
		if i >= 28 {
			srv = server2
		}
		lib := libs[i%len(libs)]
		ts := fmt.Sprintf("2025-01-%02dT%02d:00:00Z", (i%28)+1, i%24)
		var ended any = fmt.Sprintf("2025-01-%02dT%02d:30:00Z", (i%28)+1, i%24)
		if i == 39 {
			ended = nil
		}
		watchMS := int64((i%5 + 1) * 60000)
		if lib == "4K Movies" {
			watchMS *= 3
		}
		rows = append(rows, seedRow{
			serverID: srv,
			session:  fmt.Sprintf("sess-%d", i),
			account:  fmt.Sprintf("acc-%d", i%3),
			item:     fmt.Sprintf("item-%d", i),
			title:    fmt.Sprintf("Title %d", i),
			person:   fmt.Sprintf("User %d", i%3),
			watchMS:  watchMS,
			started:  ts,
			ended:    ended,
			library:  lib,
		})
	}
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		for _, r := range rows {
			if _, err := tx.ExecContext(ctx, `INSERT INTO plex_playbacks(
				media_server_id, session_key, account_key, item_key, title, person, device,
				method, state, position_ms, duration_ms, watch_ms, started_at, seen_at, ended_at, library
			) VALUES (?, ?, ?, ?, ?, ?, 'TV', 'direct_play', 'playing', 1000, 3600000, ?, ?, ?, ?, ?)`,
				r.serverID, r.session, r.account, r.item, r.title, r.person, r.watchMS, r.started, r.started, r.ended, r.library); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPlaybackLibraryQueryPlans(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	m1, err := Add(ctx, w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: "http://plex-1.invalid", Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	m2, err := Add(ctx, w.s, w.v, Input{Name: "Jellyfin", Kind: "jellyfin", URL: "http://jf-2.invalid", Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	seedPlaybackLibraryRows(t, w, m1.ID, m2.ID)

	assertPlans := func(phase string) {
		t.Helper()

		// 1. Single-server distinct libraries uses covering index without temp B-tree for DISTINCT.
		libSingleSQL := "SELECT library FROM " + playbackLibrariesFrom("media_server_id = ?") + " WHERE 1=1 ORDER BY lower(library), library"
		plan := playbackExplainPlan(t, w, libSingleSQL, m1.ID)
		if !strings.Contains(plan, "COVERING INDEX plex_playbacks_library (media_server_id=?)") || strings.Contains(plan, "TEMP B-TREE FOR DISTINCT") {
			t.Fatalf("%s single-server Libraries plan regressed:\n%s", phase, plan)
		}

		// 2. All-servers distinct libraries uses covering index.
		libAllSQL := "SELECT library FROM " + playbackLibrariesFrom("1=1") + " WHERE 1=1 ORDER BY lower(library), library"
		plan = playbackExplainPlan(t, w, libAllSQL)
		if !strings.Contains(plan, "COVERING INDEX plex_playbacks_library") {
			t.Fatalf("%s all-servers Libraries plan regressed:\n%s", phase, plan)
		}

		// 3. Single-server TopLibraries uses covering index without temp B-tree for GROUP BY.
		topSingleSQL := "SELECT rank_key, name, plays, watch_ms FROM " +
			playbackRankFrom("library", "library", "media_server_id = ? AND ended_at IS NOT NULL", " AND library <> ''") +
			" WHERE 1=1 ORDER BY watch_ms DESC, plays DESC, rank_key LIMIT 5"
		plan = playbackExplainPlan(t, w, topSingleSQL, m1.ID)
		if !strings.Contains(plan, "COVERING INDEX plex_playbacks_library (media_server_id=?)") || strings.Contains(plan, "TEMP B-TREE FOR GROUP BY") {
			t.Fatalf("%s single-server TopLibraries plan regressed:\n%s", phase, plan)
		}

		// 4. All-servers TopLibraries uses covering index.
		topAllSQL := "SELECT rank_key, name, plays, watch_ms FROM " +
			playbackRankFrom("library", "library", "1=1 AND ended_at IS NOT NULL", " AND library <> ''") +
			" WHERE 1=1 ORDER BY watch_ms DESC, plays DESC, rank_key LIMIT 5"
		plan = playbackExplainPlan(t, w, topAllSQL)
		if !strings.Contains(plan, "COVERING INDEX plex_playbacks_library") {
			t.Fatalf("%s all-servers TopLibraries plan regressed:\n%s", phase, plan)
		}

		// 5. Filtered totals by library seek plex_playbacks_library by (media_server_id, library).
		totalsByLibSQL := "SELECT COUNT(*), COALESCE(SUM(watch_ms), 0), COUNT(DISTINCT account_key) FROM plex_playbacks WHERE media_server_id = ? AND ended_at IS NOT NULL AND library = ?"
		plan = playbackExplainPlan(t, w, totalsByLibSQL, m1.ID, "Movies")
		if !strings.Contains(plan, "INDEX plex_playbacks_library (media_server_id=? AND library=?)") {
			t.Fatalf("%s library-filtered totals plan regressed:\n%s", phase, plan)
		}

		// 6. History stays newest-first without a sort: unfiltered on plex_playbacks_history,
		// library-filtered on either index but never through a temp B-tree.
		histUnfilteredSQL := "SELECT id FROM plex_playbacks WHERE media_server_id = ? AND ended_at IS NOT NULL ORDER BY started_at DESC, id DESC LIMIT 50 OFFSET 0"
		plan = playbackExplainPlan(t, w, histUnfilteredSQL, m1.ID)
		if !strings.Contains(plan, "INDEX plex_playbacks_history (media_server_id=?)") {
			t.Fatalf("%s unfiltered History plan regressed:\n%s", phase, plan)
		}
		histFilteredSQL := "SELECT id FROM plex_playbacks WHERE media_server_id = ? AND ended_at IS NOT NULL AND library = ? ORDER BY started_at DESC, id DESC LIMIT 50 OFFSET 0"
		plan = playbackExplainPlan(t, w, histFilteredSQL, m1.ID, "Movies")
		if strings.Contains(plan, "TEMP B-TREE") {
			t.Fatalf("%s library-filtered History plan regressed:\n%s", phase, plan)
		}

		// 6b. A library and a date range together seek the library index on started_at.
		weekSQL := "SELECT COUNT(*), COALESCE(SUM(watch_ms), 0) FROM plex_playbacks WHERE media_server_id = ? AND ended_at IS NOT NULL AND library = ? AND started_at >= ? AND started_at < ?"
		plan = playbackExplainPlan(t, w, weekSQL, m1.ID, "Movies", "2025-01-01T00:00:00Z", "2025-01-08T00:00:00Z")
		if !strings.Contains(plan, "started_at>? AND started_at<?") {
			t.Fatalf("%s library and date range plan regressed:\n%s", phase, plan)
		}

		// 7. Sibling guard: Tautulli duplicate check still uses plex_playbacks_history with started_at>.
		plan = playbackExplainPlan(t, w, insertImported, make([]any, 22)...)
		if !strings.Contains(plan, "INDEX plex_playbacks_history") || !strings.Contains(plan, "started_at>") {
			t.Fatalf("%s Tautulli duplicate check plan regressed:\n%s", phase, plan)
		}
	}

	assertPlans("pre-ANALYZE")
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "ANALYZE")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	assertPlans("post-ANALYZE")
	// A big history: 200k plays on two servers and seven libraries (stats from a real ANALYZE). SQLite picks
	// indexes from these numbers, so the plans must hold at that size too.
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			"DELETE FROM sqlite_stat1 WHERE tbl = 'plex_playbacks'",
			"INSERT INTO sqlite_stat1(tbl, idx, stat) VALUES ('plex_playbacks', NULL, '200000')",
			"INSERT INTO sqlite_stat1(tbl, idx, stat) VALUES ('plex_playbacks', 'plex_playbacks_history', '200000 100000 1 1')",
			"INSERT INTO sqlite_stat1(tbl, idx, stat) VALUES ('plex_playbacks', 'plex_playbacks_library', '200000 100000 14286 1 1 1 1')",
			"INSERT INTO sqlite_stat1(tbl, idx, stat) VALUES ('plex_playbacks', 'plex_playbacks_title', '200000 200000')",
			"INSERT INTO sqlite_stat1(tbl, idx, stat) VALUES ('plex_playbacks', 'plex_playbacks_file', '200000 200000')",
			"INSERT INTO sqlite_stat1(tbl, idx, stat) VALUES ('plex_playbacks', 'plex_playbacks_version', '200000 200000')",
			"INSERT INTO sqlite_stat1(tbl, idx, stat) VALUES ('plex_playbacks', 'plex_playbacks_active', '200 200 1 1 1')",
			"ANALYZE sqlite_schema",
		} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Read connections keep the stats they loaded; open fresh ones.
	w.s.Read().SetMaxIdleConns(0)
	assertPlans("large-history")

	now := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)

	single := readPlaybackForTest(t, w, m1, playbackFilter{}, now)
	if len(single.Libraries) != 3 || single.Libraries[0].Name != "4K Movies" || single.Libraries[1].Name != "Movies" || single.Libraries[2].Name != "TV Shows" {
		t.Fatalf("unexpected single-server Libraries: %+v", single.Libraries)
	}
	if len(single.TopLibraries) != 3 || single.TopLibraries[0].Name != "4K Movies" {
		t.Fatalf("unexpected single-server TopLibraries: %+v", single.TopLibraries)
	}
	if single.Plays != 28 {
		t.Fatalf("expected 28 ended plays on server 1, got %d", single.Plays)
	}

	all := readPlaybackForTest(t, w, domain.MediaServer{}, playbackFilter{}, now)
	if len(all.Libraries) != 3 || all.Plays != 39 {
		t.Fatalf("unexpected all-servers summary: libs=%+v plays=%d", all.Libraries, all.Plays)
	}

	filtered := readPlaybackForTest(t, w, m1, playbackFilter{library: "4K Movies"}, now)
	if filtered.Plays != 7 || len(filtered.TopLibraries) != 1 || filtered.TopLibraries[0].Name != "4K Movies" {
		t.Fatalf("unexpected library-filtered summary: plays=%d top=%+v", filtered.Plays, filtered.TopLibraries)
	}
}
