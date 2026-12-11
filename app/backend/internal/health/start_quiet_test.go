package health

import (
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// In the first minutes after start a Downloader that is not up yet (a VPN
// still connecting) shows on the Health page but sends no Alert; one that
// comes up in time never sends any, one still down after sends one.
func TestStartQuiet(t *testing.T) {
	w := newWorld(t)
	start := time.Date(2026, 12, 7, 18, 40, 0, 0, time.UTC)
	now := start
	w.e.StartedAt = start
	w.e.Now = func() time.Time { return now }
	w.addDownloader(t, "Late", "unreachable")
	w.addDownloader(t, "Gone", "unreachable")
	w.exec(t, "INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('this_app', 'health_flap_guard', '1', 't', '{}', 't', '{}')")

	for _, m := range []int{0, 5, 10} {
		now = start.Add(time.Duration(m) * time.Minute)
		w.run(t)
	}
	if n := len(dlEvents(w.events(t))); n != 0 {
		t.Fatalf("%d Downloader events during the start-up quiet", n)
	}
	w.exec(t, "UPDATE downloaders SET state = 'ok' WHERE name = 'Late'")
	now = start.Add(16 * time.Minute)
	w.run(t)
	es := dlEvents(w.events(t))
	if len(es) != 1 || es[0].Data["subject"] != "Gone" {
		t.Fatalf("after the quiet: %+v", es)
	}
}

func dlEvents(es []domain.Event) []domain.Event {
	var out []domain.Event
	for _, e := range es {
		if e.Data["kind"] == "downloader" {
			out = append(out, e)
		}
	}
	return out
}
