//go:build linux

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

// folderPlugin is an engine, all stopped, whose plugin was approved for the
// folder it returns.
func folderPlugin(t *testing.T) (*listServer, *plugins.Engine, string) {
	t.Helper()
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	m := mux(e)
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
	ls.publishWith("1.0.1", []byte("v101"), 2, func(man map[string]any) {
		man["access"] = map[string]any{"hosts": []string{"controlplane.tailscale.com"}, "actions": []string{},
			"folders": []any{map[string]any{"name": "music", "mode": "read", "required": true}}}
	})
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusUnprocessableEntity)
	music := filepath.Join(t.TempDir(), "music")
	os.Mkdir(music, 0o700)
	callBody(t, m, "POST", "/api/v1/plugins/tailscale/approve", `{"folders":{"music":`+jsonStr(music)+`}}`, http.StatusOK)
	e.StopAll()
	return ls, e, music
}

// startWithoutFolder starts the app while the folder is missing, which turns
// the plugin off, and then puts the folder back.
func startWithoutFolder(t *testing.T, e *plugins.Engine, music string) (*plugins.Engine, *pluginstest.FakeRunner) {
	t.Helper()
	os.Rename(music, music+".away")
	next, run := restart(e, e.ListURL)
	t.Cleanup(next.StopAll)
	next.StartEnabled()
	if why, _ := plugin(t, next)["disabled_reason"].(string); len(run.Starts) != 0 || !strings.Contains(why, "moved or changed") {
		t.Fatalf("folder missing: %d starts, %q", len(run.Starts), why)
	}
	os.Rename(music+".away", music)
	return next, run
}

// A share that was not mounted when HolyArrs started turns the plugin off. It
// starts again by itself once the chosen folder is back, at the next start of
// HolyArrs or while it runs, and never for another folder at the same path.
func TestPluginStartsWhenItsFolderIsBack(t *testing.T) {
	_, e, music := folderPlugin(t)
	first, _ := startWithoutFolder(t, e, music)

	next, run := restart(first, first.ListURL)
	t.Cleanup(next.StopAll)
	next.StartEnabled()
	runUntilStarted(t, next, run)
	next.StopAll()

	next, run = startWithoutFolder(t, next, music)
	os.Rename(music, music+".away")
	next.FolderEvery = 10 * time.Millisecond
	started := make(chan struct{}, 1)
	next.Runner = signalRunner{run, started}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go next.Run(ctx)
	os.Mkdir(music, 0o700)
	select {
	case <-started:
		t.Fatal("started with another folder")
	case <-time.After(300 * time.Millisecond):
	}
	os.Remove(music)
	os.Rename(music+".away", music)
	select {
	case <-started:
	case <-time.After(30 * time.Second):
		t.Fatal("not started after the folder came back while HolyArrs runs")
	}
}

// The folder coming back starts nothing that is off for another reason.
func TestFolderBackStartsNothingElse(t *testing.T) {
	stays := func(t *testing.T, e *plugins.Engine, run *pluginstest.FakeRunner, reason string) {
		t.Helper()
		plugins.LookForFoldersForTest(e)
		p := plugin(t, e)
		if why, _ := p["disabled_reason"].(string); len(run.Starts) != 0 || p["enabled"] != false || !strings.Contains(why, reason) {
			t.Fatalf("%d starts, %v", len(run.Starts), p)
		}
	}
	t.Run("stopped by the owner", func(t *testing.T) {
		_, e, music := folderPlugin(t)
		next, run := startWithoutFolder(t, e, music)
		if err := next.Stop("tailscale"); err != nil {
			t.Fatal(err)
		}
		stays(t, next, run, "stopped by the owner")
	})
	t.Run("blocked meanwhile", func(t *testing.T) {
		ls, e, music := folderPlugin(t)
		next, run := startWithoutFolder(t, e, music)
		ls.mu.Lock()
		ls.block = ls.sign(plugins.List{Kind: plugins.KindBlocklist, Counter: 9, Entries: []plugins.Entry{{ID: "tailscale"}}})
		ls.mu.Unlock()
		if err := next.CheckBlocklist(context.Background()); err != nil {
			t.Fatal(err)
		}
		stays(t, next, run, "block")
	})
	t.Run("offline mode", func(t *testing.T) {
		_, e, music := folderPlugin(t)
		next, run := startWithoutFolder(t, e, music)
		t.Setenv("HOLYARRS_OFFLINE", "on")
		plugins.LookForFoldersForTest(next)
		t.Setenv("HOLYARRS_OFFLINE", "")
		if p := plugin(t, next); len(run.Starts) != 0 || p["enabled"] != false {
			t.Fatalf("offline: %d starts, %v", len(run.Starts), p)
		}
	})
}
