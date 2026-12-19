package downloads

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A protocol is a dead route only while two Releases stalled on every Downloader
// of it within a day and none has moved since.
func TestDeadRoutes(t *testing.T) {
	ctx := context.Background()
	s, v := openSettingsWorld(t)
	now := time.Now()
	a, err := Add(ctx, s, v, Input{Name: "a", Adapter: "nzbget", URL: "http://10.0.0.5:6789"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{Store: s}
	put := func(did int64, ext, state, reason string, progress float64, ago time.Duration) {
		t.Helper()
		at := now.Add(-ago)
		err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, external_id, state, state_reason, progress, started_by, progress_at, finished_at)
				VALUES (?, 'system', ?, 'system', ?, ?, ?, ?, ?, '{}', ?, ?)`, database.FormatTime(at), database.FormatTime(at), did, ext, state, reason, progress, database.FormatTime(at), database.FormatTime(at))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	dead := func() map[string]time.Time {
		t.Helper()
		out, err := m.DeadRoutes(ctx, now)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if len(dead()) != 0 {
		t.Fatalf("no stall yet: %v", dead())
	}
	stall := mediafiles.StallReasonPrefix + "1 hour"
	put(a.ID, "s0", "failed", stall, 0, 70*time.Minute)
	if len(dead()) != 0 {
		t.Fatalf("one stall is a dead torrent, not a dead route: %v", dead())
	}
	put(a.ID, "s1", "failed", stall, 0.0087, time.Hour)
	d := dead()
	if until, ok := d[a.Protocol]; !ok || until.Sub(now.Add(23*time.Hour)).Abs() > time.Minute {
		t.Fatalf("after a stall: %v", d)
	}
	// #2046: the next Release was sent and failed at once for its files, and
	// another was only sent: neither moved a byte, so the route stays dead.
	put(a.ID, "pdfilm", "failed", "dangerous files: x.js", 0, 59*time.Minute)
	put(a.ID, "sent", "sent", "", 0, 30*time.Minute)
	if _, ok := dead()[a.Protocol]; !ok {
		t.Fatalf("a send or a quick failure counted as moving: %v", dead())
	}
	// A second Downloader of the same protocol that never stalled keeps it alive,
	// and a grab tries it first.
	b, err := Add(ctx, s, v, Input{Name: "b", Adapter: "nzbget", URL: "http://10.0.0.6:6789"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if len(dead()) != 0 {
		t.Fatalf("with a working Downloader: %v", dead())
	}
	st, _, err := m.StalledDownloaders(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	// The health line says Stalled for a, not Working; b still works.
	if h := StalledHealth(HealthOf(a, now), st[a.ID]); h.State != "stalled" || h.Label != "Stalled" {
		t.Fatalf("health of the stalled one: %+v", h)
	}
	if h := StalledHealth(HealthOf(b, now), st[b.ID]); h.State != "working" {
		t.Fatalf("health of the working one: %+v", h)
	}
	if got := stalledLast([]domain.Downloader{a, b}, st); got[0].ID != b.ID || got[1].ID != a.ID {
		t.Fatalf("order: %d, %d; want the working one first", got[0].ID, got[1].ID)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloaders SET state = 'disabled' WHERE id = ?", b.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Real progress after the stall: alive again.
	put(a.ID, "ok1", "downloading", "", 0.2, 10*time.Minute)
	if len(dead()) != 0 {
		t.Fatalf("it moved after the stall: %v", dead())
	}
}

// An old stall (past its day) does not hold anything.
func TestDeadRoutesOldStall(t *testing.T) {
	ctx := context.Background()
	s, v := openSettingsWorld(t)
	a, err := Add(ctx, s, v, Input{Name: "a", Adapter: "nzbget", URL: "http://10.0.0.5:6789"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	at := database.FormatTime(time.Now().Add(-30 * time.Hour))
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, external_id, state, state_reason, started_by)
			VALUES (?, 'system', ?, 'system', ?, 'x', 'failed', ?, '{}')`, at, at, a.ID, mediafiles.StallReasonPrefix+"1 hour")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if d, err := (&Manager{Store: s}).DeadRoutes(ctx, time.Now()); err != nil || len(d) != 0 {
		t.Fatalf("old stall: %v %v", d, err)
	}
}

// A health that already says more (paused, resting, not answering) is kept.
func TestStalledHealthKeepsOtherStates(t *testing.T) {
	now := time.Now()
	until := now.Add(time.Hour)
	if h := StalledHealth(HealthView{State: "working", Label: "Working"}, time.Time{}); h.State != "working" {
		t.Fatalf("no stall: %+v", h)
	}
	for _, st := range []string{"paused", "resting", "not_answering", "sign_in_refused"} {
		if h := StalledHealth(HealthView{State: st}, until); h.State != st {
			t.Fatalf("%s became %+v", st, h)
		}
	}
	if h := StalledHealth(HealthView{State: "working"}, until); !strings.Contains(h.Text, until.UTC().Format("15:04 UTC")) {
		t.Fatalf("text: %q", h.Text)
	}
}
