package plugins_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins/pluginstest"
)

// Offline mode starts no plugin process; the plugin stays installed and
// enabled, and starts again once offline mode is off and HolyArrs restarts.
func TestOfflineStartsNoPlugins(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	if _, err := e.Install(context.Background(), "tailscale"); err != nil {
		t.Fatal(err)
	}
	e.StopAll()

	t.Setenv(outbound.EnvOffline, "on")
	run := &pluginstest.FakeRunner{}
	e2 := &plugins.Engine{Dir: e.Dir, ListURL: e.ListURL, Keys: e.Keys, Runner: run, HTTP: e.HTTP}
	defer e2.StopAll()
	e2.StartEnabled()
	if len(run.Starts) != 0 {
		t.Fatalf("plugin started while offline: %d", len(run.Starts))
	}
	if err := e2.Start(context.Background(), "tailscale"); !errors.Is(err, plugins.ErrOfflineNotStarted) {
		t.Fatalf("Start while offline: %v", err)
	}
	p := row(t, call(t, mux(e2), "GET", "/api/v1/plugins", http.StatusOK), "tailscale")
	if p["installed"] != true || p["enabled"] != true || p["running"] != false || p["disabled_reason"] != "not started: offline mode is on" {
		t.Fatalf("row while offline: %v", p)
	}

	t.Setenv(outbound.EnvOffline, "")
	run3 := &pluginstest.FakeRunner{}
	e3 := &plugins.Engine{Dir: e.Dir, ListURL: e.ListURL, Keys: e.Keys, Runner: run3, HTTP: e.HTTP}
	defer e3.StopAll()
	e3.StartEnabled()
	if len(run3.Starts) != 1 {
		t.Fatalf("plugin not started after offline mode went off: %d", len(run3.Starts))
	}
}

// With add-on updates off, a plugin put on the blocklist is still stopped
// by the scheduled check, using the cached plugin list.
func TestAutoUpdatesOffBlocklistStillStops(t *testing.T) {
	t.Setenv("HOLYARRS_ADDON_UPDATES", "off")
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	if _, err := e.Install(context.Background(), "tailscale"); err != nil {
		t.Fatal(err)
	}
	ls.mu.Lock()
	ls.block = ls.sign(plugins.List{Kind: plugins.KindBlocklist, Counter: 2, Entries: []plugins.Entry{{ID: "tailscale"}}})
	ls.list = []byte("not served while off") // the cached list must be used
	ls.mu.Unlock()
	e.BlockEvery = time.Hour
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	go e.Run(ctx)
	for ctx.Err() == nil {
		p := row(t, call(t, mux(e), "GET", "/api/v1/plugins", http.StatusOK), "tailscale")
		if p["enabled"] == false {
			if r, _ := p["disabled_reason"].(string); !strings.Contains(r, "block") {
				t.Fatalf("disabled for another reason: %v", p)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("blocked plugin not stopped while add-on updates are off")
}

// Offline mode with a cached list that fails its check: the plugin is not
// parked with "Couldn't check the plugin list" but shows offline mode as the
// reason, and one parked earlier shows it too; with offline mode off it starts.
func TestOfflineBadCacheSaysOffline(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	if _, err := e.Install(context.Background(), "tailscale"); err != nil {
		t.Fatal(err)
	}
	e.StopAll()
	write(t, e.Dir, "blocklist.json", "not json")

	t.Setenv(outbound.EnvOffline, "on")
	e2, run := restart(e, e.ListURL)
	e2.StartEnabled()
	if p := plugin(t, e2); p["enabled"] != true || p["disabled_reason"] != plugins.ErrOfflineNotStarted.Error() || len(run.Starts) != 0 {
		t.Fatalf("offline, bad cache: %v", p)
	}

	// Parked before offline mode was turned on: the reason says offline too.
	t.Setenv(outbound.EnvOffline, "")
	e3, _ := restart(e, e.ListURL)
	e3.StartEnabled() // parks it (the bad cache), the check runs only in Run
	t.Setenv(outbound.EnvOffline, "on")
	if p := plugin(t, e3); p["disabled_reason"] != plugins.ErrOfflineNotStarted.Error() {
		t.Fatalf("parked plugin while offline: %v", p)
	}

	t.Setenv(outbound.EnvOffline, "")
	e4, run4 := restart(e, e.ListURL)
	e4.StartEnabled()
	runUntilStarted(t, e4, run4)
}
