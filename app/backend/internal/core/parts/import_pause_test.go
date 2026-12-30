package parts

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// #1884: while an import runs, automatic searches, grabs and list syncs
// wait; they run again when it ends, and a move whose Job died in a crash
// holds nothing.
func TestImportPausesSearchesAndSyncs(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()
	c := &Control{Store: s, Reg: jobs.NewRegistry()}
	if err := c.Load(ctx); err != nil {
		t.Fatal(err)
	}
	q := jobs.New(s, jobs.Options{})
	jid, _, err := q.Enqueue(ctx, "migrate_move", nil, nil, "", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	fresh := func() { c.imp.at.Store(0) }
	held := func(kind string) bool {
		fresh()
		return c.Held(ctx, s.Read(), kind, nil)
	}
	for _, k := range []string{"search_slot", "search_missing", "feed_check", "sync_plex_watchlists", "sync_outside_lists"} {
		if held(k) {
			t.Fatalf("%s held with no import", k)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO moves (id, created_at, owner_id, state, job_id) VALUES (1, '2026-12-09T00:00:00Z', 1, 'running', ?)", jid)
	fresh()
	if !c.Active() {
		t.Fatal("the gate is not active while an import runs")
	}
	for _, k := range []string{"search_slot", "search_missing", "search_season", "search_album", "feed_check", "grab_held", "send_group", "sync_plex_watchlists", "sync_outside_lists"} {
		if !held(k) {
			t.Fatalf("%s not held while an import runs", k)
		}
		fresh()
		if !c.KindOff(k) {
			t.Fatalf("%s still scheduled while an import runs", k)
		}
	}
	fresh()
	for _, k := range c.OffKinds() {
		if k == "migrate_move" || k == "scan_title" {
			t.Fatalf("%s held by the import pause", k)
		}
	}
	if held("migrate_move") || held("rescan_title") {
		t.Fatal("the import's own work is held")
	}
	// A crash: the move's Job is gone, so nothing waits on it.
	exec("UPDATE jobs SET state = 'failed' WHERE id = ?", jid)
	if held("search_slot") || held("sync_plex_watchlists") {
		t.Fatal("a dead import still holds searches")
	}
	// Done: searches run again.
	exec("UPDATE jobs SET state = 'running' WHERE id = ?", jid)
	if !held("search_slot") {
		t.Fatal("running again but not held")
	}
	exec("UPDATE moves SET state = 'done' WHERE id = 1")
	if held("search_slot") {
		t.Fatal("still held after the import finished")
	}
}
