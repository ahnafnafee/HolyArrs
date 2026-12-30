package health

import (
	"context"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
)

type send struct {
	state string
	age   time.Duration
}

// unconfirmed writes a send record of Downloader 1, made age ago.
func (w *world) unconfirmed(t *testing.T, id int, state string, age time.Duration) {
	t.Helper()
	w.exec(t, `INSERT INTO downloader_attempts (id, downloader_id, release_id, slot_id, version_id, marker, category, state, created_at, updated_at)
		VALUES (?, 1, ?, ?, ?, ?, 'holyarrs', ?, ?, '2026-10-01T00:00:00Z')`,
		id, id, id, id, id, state, w.now.Add(-age).Format(time.RFC3339Nano))
}

// A send with an unknown outcome gets a line on its Downloader after 15
// minutes, until a person or HolyArrs settles it.
func TestUnconfirmedSendCheck(t *testing.T) {
	const one = `HolyArrs can't tell whether Lab got 1 download. Look in Lab, then press Give up on it in Settings > Downloaders. A download already there stays`
	const two = `HolyArrs can't tell whether Lab got 2 downloads. Look in Lab, then press Give up on it for each in Settings > Downloaders. Downloads already there stay`
	old := send{"pending", time.Hour}
	young := send{"pending", time.Minute}
	for _, c := range []struct {
		name    string
		sends   []send
		state   string
		removed bool
		want    string
	}{
		{name: "none", state: "ok"},
		{name: "one", sends: []send{old}, state: "ok", want: one},
		{name: "several", sends: []send{old, old}, state: "ok", want: two},
		{name: "young", sends: []send{young}, state: "ok"},
		{name: "one old one young", sends: []send{old, young}, state: "ok", want: one},
		{name: "ended", sends: []send{{"resolved", time.Hour}, {"abandoned", time.Hour}}, state: "ok"},
		{name: "unreachable", sends: []send{old}, state: "unreachable", want: one},
		{name: "sign-in refused", sends: []send{old}, state: "auth_failed", want: one},
		{name: "paused", sends: []send{old}, state: "disabled", want: one},
		{name: "removed", sends: []send{old}, state: "ok", removed: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.addDownloader(t, "Lab", c.state)
			w.exec(t, `UPDATE downloaders SET removed = ?`, c.removed)
			for i, s := range c.sends {
				w.unconfirmed(t, i+1, s.state, s.age)
			}
			got, ok := w.run(t)["unconfirmed_send:1"]
			if ok != (c.want != "") || got.Message != c.want {
				t.Fatalf("got %+v, want %q", got, c.want)
			}
			if ok && (got.State != Warning || got.Kind != "unconfirmed_send" || got.Subject != "Lab") {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

// An outage must not drop the line: that would alert again when it is back.
// Give up on it then clears it on the group's re-run.
func TestUnconfirmedSendAlertsOnceAndClears(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	w.addDownloader(t, "Lab", "ok")
	w.unconfirmed(t, 1, "pending", time.Hour)
	for _, state := range []string{"ok", "unreachable", "ok"} {
		w.exec(t, `UPDATE downloaders SET state = ?`, state)
		w.run(t)
		if _, ok := w.run(t)["unconfirmed_send:1"]; !ok {
			t.Fatalf("no line while %s", state)
		}
	}
	broke := 0
	for _, ev := range w.events(t) {
		if ev.Kind == domain.EventHealthBroken && ev.Data["check"] == "unconfirmed_send:1" {
			broke++
		}
	}
	if broke != 1 {
		t.Fatalf("%d health_broken Events, want 1", broke)
	}
	if err := (&downloads.Manager{Store: w.s}).AbandonAttempt(ctx, 1, 1, domain.System); err != nil {
		t.Fatal(err)
	}
	cs, err := w.e.RunOnly(ctx, "downloader")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		if c.Kind == "unconfirmed_send" {
			t.Fatalf("still warns after Give up on it: %+v", c)
		}
	}
}
