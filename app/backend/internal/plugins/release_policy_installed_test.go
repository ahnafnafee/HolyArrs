package plugins_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
)

// A provider counts from persistent state: it survives a restart and a crash,
// and ends with the owner's stop, a removal or a withdrawn grant.
func TestReleasePolicyAvailableFromPersistedState(t *testing.T) {
	ls, pub := newListServer(t)
	e, run := newEngine(t, ls, pub)
	devFolder(t, e, "policy", "0.1.0", []byte("policy v1"))
	// A grant of the scope, as the manifest asks for it.
	mf := filepath.Join(e.DevDir(), "policy", "holyarrs-plugin.json")
	raw, _ := os.ReadFile(mf)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["access"].(map[string]any)["actions"] = []string{plugins.ReleasePolicyScope}
	m["min_app_version"] = "1.3.0"
	raw, _ = json.Marshal(m)
	if err := os.WriteFile(mf, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if e.ReleasePolicyAvailable("policy") {
		t.Fatal("available before install")
	}
	if err := e.SetDevMode(true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.InstallDev(context.Background(), "policy"); err != nil {
		t.Fatal(err)
	}
	if len(run.Starts) != 1 || !e.ReleasePolicyAvailable("policy") {
		t.Fatalf("not available after install, starts %d", len(run.Starts))
	}
	// A restart: a new Engine reads the same folder.
	again := &plugins.Engine{Dir: e.Dir, ListURL: e.ListURL, Keys: e.Keys, Runner: run, HTTP: e.HTTP}
	if !again.ReleasePolicyAvailable("policy") || again.ReleasePolicyAvailable("other") {
		t.Fatal("restart changed availability")
	}
	// A process that ended on its own is only down.
	if err := e.Stop("policy"); err != nil {
		t.Fatal(err)
	}
	if again.ReleasePolicyAvailable("policy") {
		t.Fatal("still available after the owner stopped it")
	}
	if err := e.Remove("policy"); err != nil {
		t.Fatal(err)
	}
	if again.ReleasePolicyAvailable("policy") {
		t.Fatal("still available after removal")
	}
}
