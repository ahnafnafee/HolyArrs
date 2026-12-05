package plugins_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins/pluginstest"
)

// #1205: after an update the cached lists can fail their check (signed with
// the key used before a key change, or damaged or missing). Start-up does
// not wait on the network: the plugins wait with a plain reason, and the
// first check in Run, as the app runs it, starts them.
func TestStartAfterBadCache(t *testing.T) {
	for _, tc := range []struct {
		name string
		hurt func(t *testing.T, dir string)
	}{
		{"older signing key", func(t *testing.T, dir string) {
			old, _ := newListServer(t) // a list server with another key
			write(t, dir, "blocklist.json", string(old.block))
		}},
		{"damaged", func(t *testing.T, dir string) { write(t, dir, "blocklist.json", "not json") }},
		{"missing", func(t *testing.T, dir string) { _ = os.Remove(filepath.Join(dir, "blocklist.json")) }},
		{"plugin list damaged", func(t *testing.T, dir string) { write(t, dir, "list.json", "") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ls, pub := newListServer(t)
			e, _ := newEngine(t, ls, pub)
			if _, err := e.Install(context.Background(), "tailscale"); err != nil {
				t.Fatal(err)
			}
			e.StopAll()
			tc.hurt(t, e.Dir)
			e2, run := restart(e, e.ListURL)
			e2.StartEnabled()
			if p := plugin(t, e2); p["enabled"] != false || p["disabled_reason"] != "Couldn't check the plugin list. Plugins start again once plugins.holyarrs.com can be reached." {
				t.Fatalf("waiting plugin: %v", p)
			}
			runUntilStarted(t, e2, run)
		})
	}
}

// Offline at start-up: start-up returns at once, the plugin waits with the
// plain reason through failed checks, and starts once the server answers.
func TestStartAfterBadCacheOffline(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	if _, err := e.Install(context.Background(), "tailscale"); err != nil {
		t.Fatal(err)
	}
	e.StopAll()
	write(t, e.Dir, "blocklist.json", "not json")
	e2, run := restart(e, "https://127.0.0.1:1/list")
	began := time.Now()
	e2.StartEnabled()
	if d := time.Since(began); d > 5*time.Second {
		t.Fatalf("start-up waited %v", d)
	}
	if err := e2.CheckBlocklist(context.Background()); err == nil {
		t.Fatal("offline check passed")
	}
	if p := plugin(t, e2); p["enabled"] != false || !strings.Contains(p["disabled_reason"].(string), "can be reached") {
		t.Fatalf("offline plugin: %v", p)
	}
	e2.ListURL = ls.srv.URL + "/list"
	runUntilStarted(t, e2, run)
}

// Installs an earlier build already left off with the raw cache error start
// on the next start-up; plugins the owner stopped, or the blocklist holds,
// stay off.
func TestStartAfterBadCacheOnlyListReasons(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	if _, err := e.Install(context.Background(), "tailscale"); err != nil {
		t.Fatal(err)
	}
	e.StopAll()
	good, _ := os.ReadFile(filepath.Join(e.Dir, "blocklist.json"))
	write(t, e.Dir, "blocklist.json", "not json")
	e1, _ := restart(e, "https://127.0.0.1:1/list")
	if err := e1.Start(context.Background(), "tailscale"); err == nil {
		t.Fatal("started on a damaged cache")
	}
	if p := plugin(t, e1); !strings.HasPrefix(p["disabled_reason"].(string), "cached blocklist:") {
		t.Fatalf("old-style reason: %v", p)
	}
	write(t, e.Dir, "blocklist.json", string(good))
	e2, run := restart(e, e.ListURL)
	e2.StartEnabled()
	if n := len(run.Starts); n != 1 {
		t.Fatalf("stuck plugin not started: %d", n)
	}

	if err := e2.Stop("tailscale"); err != nil {
		t.Fatal(err)
	}
	e3, run3 := restart(e, e.ListURL)
	e3.StartEnabled()
	if err := e3.CheckBlocklist(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(run3.Starts); n != 0 || plugin(t, e3)["enabled"] != false {
		t.Fatal("owner-stopped plugin started")
	}
}

func restart(e *plugins.Engine, listURL string) (*plugins.Engine, *pluginstest.FakeRunner) {
	run := &pluginstest.FakeRunner{}
	return &plugins.Engine{Dir: e.Dir, ListURL: listURL, Keys: e.Keys, Runner: run, HTTP: e.HTTP}, run
}

func plugin(t *testing.T, e *plugins.Engine) map[string]any {
	t.Helper()
	return row(t, call(t, mux(e), "GET", "/api/v1/plugins", http.StatusOK), "tailscale")
}

// runUntilStarted runs the background check as the app does, waits for the
// plugin to start, then stops the check and reads the plugin once nothing
// else is writing.
func runUntilStarted(t *testing.T, e *plugins.Engine, run *pluginstest.FakeRunner) {
	t.Helper()
	started := make(chan struct{}, 1)
	e.Runner = signalRunner{run, started}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.Run(ctx); close(done) }()
	select {
	case <-started:
	case <-time.After(30 * time.Second):
	}
	cancel()
	<-done
	if p := plugin(t, e); p["enabled"] != true || p["disabled_reason"] != nil {
		t.Fatalf("plugin not started by the check: %v", p)
	}
}

// signalRunner tells the test when a plugin starts.
type signalRunner struct {
	*pluginstest.FakeRunner
	started chan struct{}
}

func (r signalRunner) Start(ctx context.Context, spec plugins.Spec) (plugins.Process, error) {
	p, err := r.FakeRunner.Start(ctx, spec)
	if err == nil {
		select {
		case r.started <- struct{}{}:
		default:
		}
	}
	return p, err
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
