package downloads

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The same Release stalling again is not counted, and a client that says it is
// moving data is never a dead route.
func TestDeadRoutesNeedNewStallsAndAQuietClient(t *testing.T) {
	ctx := context.Background()
	s, v := openSettingsWorld(t)
	now := time.Now()
	a, err := Add(ctx, s, v, Input{Name: "a", Adapter: "nzbget", URL: "http://10.0.0.5:6789"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	live := &Store{}
	m := &Manager{Store: s, Sync: &Sync{Store: live}}
	exec := func(q string, args ...any) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(q, args...)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	old := database.FormatTime(now.Add(-48 * time.Hour))
	exec(`INSERT INTO sources (id, created_at, created_by, updated_at, updated_by, name, protocol, format, url, use_for, kinds, categories, limits, priority, state, extra)
		VALUES (900, ?1, '{}', ?1, '{}', 'Site', 'torrent', 'torznab', 'http://x/api', '{}', '[]', '{}', '{}', 25, 'enabled', '{}')`, old)
	n := 900
	stall := func(name string, times int, ago time.Duration) {
		t.Helper()
		n++
		at := database.FormatTime(now.Add(-ago))
		exec(`INSERT INTO releases (id, created_at, created_by, updated_at, updated_by, source_id, name, link_ref, protocol, found_by)
			VALUES (?1, ?2, 'system', ?2, 'system', 900, ?3, '', 'torrent', 'auto_search')`, n, at, name)
		exec(`INSERT INTO release_stalls (name, count, last_at) VALUES (?1, ?2, ?3) ON CONFLICT (name) DO UPDATE SET count = ?2, last_at = ?3`, name, times, at)
		exec(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, release_id, external_id, state, state_reason, started_by)
			VALUES (?1, 'system', ?1, 'system', ?2, ?3, ?3, 'failed', ?4, '{}')`, at, a.ID, n, mediafiles.StallReasonPrefix+"10 minutes")
	}
	held := func() bool {
		t.Helper()
		d, err := m.DeadRoutes(ctx, now)
		if err != nil {
			t.Fatal(err)
		}
		_, ok := d[a.Protocol]
		return ok
	}
	stall("Nobody Shares This", 2, 50*time.Minute)
	stall("Nor This", 3, 40*time.Minute)
	stall("New One", 1, 30*time.Minute)
	if held() {
		t.Fatal("repeat stalls of dead torrents counted against the Downloader")
	}
	stall("New One", 1, 25*time.Minute)
	if held() {
		t.Fatal("one Release counted twice")
	}
	stall("Another New One", 1, 20*time.Minute)
	if !held() {
		t.Fatal("two new Releases stalled on a quiet client, and the route is not dead")
	}
	// Sent again while the route is held, it stalls again: both of its stalls
	// fall in the wait, so it still counts.
	stall("New One", 2, 15*time.Minute)
	if !held() {
		t.Fatal("a second stall of a new Release lifted the hold")
	}
	for _, j := range []Job{{ID: "x", State: StateDownloading, Speed: 1}, {ID: "x", UpSpeed: 1}} {
		if live.Apply(a.ID, 1, "", []Job{j}, time.Now()); held() {
			t.Fatalf("held while the client moves data: %+v", j)
		}
	}
	if live.Apply(a.ID, 1, "", []Job{{ID: "x"}}, time.Now()); !held() {
		t.Fatal("a quiet client is not held")
	}
	if live.Apply(a.ID, 1, "", []Job{{ID: "x", UpSpeed: 1}}, time.Now().Add(-time.Hour)); !held() {
		t.Fatal("an hour-old speed counted as moving")
	}
}

// Only stalls within the wait and after the last progress add up.
func TestDeadRoutesCountsOnlyStallsSinceProgress(t *testing.T) {
	ctx := context.Background()
	s, v := openSettingsWorld(t)
	now := time.Now()
	a, err := Add(ctx, s, v, Input{Name: "a", Adapter: "nzbget", URL: "http://10.0.0.5:6789"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{Store: s}
	put := func(ext, state, reason string, ago time.Duration) {
		t.Helper()
		at := database.FormatTime(now.Add(-ago))
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, external_id, state, state_reason, started_by, progress, progress_at)
				VALUES (?1, 'system', ?1, 'system', ?2, ?3, ?4, ?5, '{}', 0.5, ?1)`, at, a.ID, ext, state, reason)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	dead := func() int {
		t.Helper()
		d, err := m.DeadRoutes(ctx, now)
		if err != nil {
			t.Fatal(err)
		}
		return len(d)
	}
	stall := mediafiles.StallReasonPrefix + "1 hour"
	put("old", "failed", stall, mediafiles.StallWait(1)+time.Hour)
	put("s1", "failed", stall, 50*time.Minute)
	if dead() != 0 {
		t.Fatal("a stall past its wait counted")
	}
	put("moving", "downloading", "", 40*time.Minute)
	put("s2", "failed", stall, 30*time.Minute)
	if dead() != 0 {
		t.Fatal("a stall before the last progress counted")
	}
	put("s3", "failed", stall, 20*time.Minute)
	if dead() != 1 {
		t.Fatal("two stalls since the last progress, and the route is not dead")
	}
}
