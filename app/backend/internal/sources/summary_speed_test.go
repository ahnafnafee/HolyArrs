package sources

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// Settings > Sources failed on a large Library: its summary read every stored
// Release from the table (#2781). Releases may only be read by an index: whole
// only from the small one that holds just their Source.
func TestSummariseNeverReadsEveryRelease(t *testing.T) {
	s, _ := openStore(t)
	plan := explainDetails(t, s.Read(), callSummariesSQL, "a", "a", "a", "a", "a", "a", "a")
	reads := 0
	for _, step := range strings.Split(plan, " | ") {
		if !strings.HasPrefix(step, "SCAN r ") && !strings.HasPrefix(step, "SEARCH r ") {
			continue
		}
		reads++
		switch step {
		case "SCAN r USING COVERING INDEX releases_source", // which Source a pick came from
			"SEARCH r USING COVERING INDEX releases_state (state=?)", // the picks
			"SEARCH r USING INDEX releases_source (source_id=?)":     // the newest one, checked below
		default:
			t.Errorf("a step reads Releases another way: %s", step)
		}
	}
	if reads != 3 || !strings.Contains(plan, "SCAN source_calls") {
		t.Fatalf("%d steps on releases, want 3, and the calls read once for the last failure:\n%s", reads, strings.ReplaceAll(plan, " | ", "\n"))
	}
}

// The answers are the ones the slow reads gave.
func TestSummariseLastResultAndPicks(t *testing.T) {
	s, _ := openStore(t)
	ctx, now := context.Background(), time.Now().UTC()
	at := func(days int) string { return database.FormatTime(now.Add(-time.Duration(days) * 24 * time.Hour)) }
	const by = `{"kind":"system"}`
	err := s.Write(ctx, func(tx *sql.Tx) error {
		ex := func(q string, args ...any) {
			if _, err := tx.Exec(q, args...); err != nil {
				t.Fatalf("%v: %s", err, q)
			}
		}
		for i := 1; i <= 4; i++ {
			ex("INSERT INTO sources (id, created_at, created_by, updated_at, updated_by, name, protocol, format, url) VALUES (?, ?, ?, ?, ?, ?, 'usenet', 'newznab', ?)",
				i, at(90), by, at(90), by, fmt.Sprint("S", i), fmt.Sprint("http://127.0.0.1:1/", i))
		}
		ex("INSERT INTO downloaders (id, created_at, created_by, updated_at, updated_by, name, adapter, protocol, url) VALUES (1, ?, ?, ?, ?, 'D', 'sabnzbd', 'usenet', 'http://127.0.0.1:1')", at(90), by, at(90), by)
		release := func(id, source int, state string, made, changed int) {
			ex("INSERT INTO releases (id, created_at, created_by, updated_at, updated_by, source_id, name, link_ref, protocol, found_by, state) VALUES (?, ?, ?, ?, ?, ?, ?, 'x', 'usenet', 'feed', ?)",
				id, at(made), by, at(changed), by, source, fmt.Sprint("R", id), state)
		}
		download := func(release any, made int) {
			ex("INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, release_id, external_id, state, started_by) VALUES (?, ?, ?, ?, 1, ?, ?, 'finished', ?)",
				at(made), by, at(made), by, release, fmt.Sprint("x", release, made), by)
		}
		// 1: chosen and downloaded twice (once lately), chosen without a Download lately, and a newer one refused.
		release(1, 1, "chosen", 60, 50)
		download(1, 40)
		download(1, 10)
		release(2, 1, "chosen", 6, 5)
		release(3, 1, "refused", 2, 1)
		// 2: only an old pick. 3: results, no pick; one was downloaded and then turned down. 4: nothing at all.
		release(4, 2, "chosen", 70, 65)
		release(5, 3, "seen", 20, 20)
		release(6, 3, "turned_down", 4, 3)
		download(6, 4)
		download(nil, 1)
		// Calls: 1 failed long ago, twice since, and works now. 2 only works. 3 failed before the kept record.
		for _, c := range []struct{ source, days, ok int }{{1, 95, 0}, {1, 30, 0}, {1, 9, 0}, {1, 2, 1}, {2, 30, 1}, {2, 3, 1}, {3, 91, 0}} {
			ex("INSERT INTO source_calls (source_id, at, op, ok, ms) VALUES (?, ?, 'search', ?, 5)", c.source, at(c.days), c.ok)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	all, err := Summarise(ctx, s.Read(), now)
	if err != nil {
		t.Fatal(err)
	}
	str := func(p *string) string {
		if p == nil {
			return "never"
		}
		return *p
	}
	for id, want := range map[int64]Summary{
		1: {LastResult: ptr(at(2)), LastGrab: ptr(at(5)), Grabs: 2, LastFailure: ptr(at(9)), LastSuccess: ptr(at(2))},
		2: {LastSuccess: ptr(at(3)), LastResult: ptr(at(70)), LastGrab: ptr(at(65))},
		3: {LastResult: ptr(at(4)), LastGrab: ptr(at(4)), Grabs: 1},
		4: {},
	} {
		got, ok := all[id]
		if !ok || str(got.LastResult) != str(want.LastResult) || str(got.LastGrab) != str(want.LastGrab) || got.Grabs != want.Grabs ||
			str(got.LastFailure) != str(want.LastFailure) || str(got.LastSuccess) != str(want.LastSuccess) {
			t.Errorf("Source %d: result %s, pick %s, %d picks, failed %s, worked %s; want %s, %s, %d, %s, %s", id,
				str(got.LastResult), str(got.LastGrab), got.Grabs, str(got.LastFailure), str(got.LastSuccess),
				str(want.LastResult), str(want.LastGrab), want.Grabs, str(want.LastFailure), str(want.LastSuccess))
		}
	}
}
