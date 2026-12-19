package plugins_test

import (
	"net/http"
	"slices"
	"testing"
)

// The owner's "hold downloads when it can't check them" choice is
// saved with the approval, kept when a later approval leaves it out, and
// only an enabled plugin granted sources.import-check counts as a holder.
func TestImportCheckHoldChoice(t *testing.T) {
	for _, c := range []struct {
		name    string
		actions []string
		bodies  []string
		want    bool
	}{
		{"off by default", []string{"sources.import-check"}, []string{`{"folders":{}}`}, false},
		{"turned on", []string{"sources.import-check"}, []string{`{"folders":{},"import_check_hold":true}`}, true},
		{"kept when left out", []string{"sources.import-check"}, []string{`{"folders":{},"import_check_hold":true}`, `{"folders":{}}`}, true},
		{"turned off again", []string{"sources.import-check"}, []string{`{"folders":{},"import_check_hold":true}`, `{"folders":{},"import_check_hold":false}`}, false},
		{"not an import checker", []string{"library.read"}, []string{`{"folders":{},"import_check_hold":true}`}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			ls, pub := newListServer(t)
			e, _ := newEngine(t, ls, pub)
			m := mux(e)
			ls.publishWith("1.0.0", []byte("chk"+c.name), 2, func(man map[string]any) {
				man["min_app_version"] = "1.3.0"
				man["access"] = map[string]any{"hosts": []string{"controlplane.tailscale.com"}, "folders": []string{}, "actions": c.actions}
			})
			call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
			for _, b := range c.bodies {
				callBody(t, m, "POST", "/api/v1/plugins/tailscale/approve", b, http.StatusOK)
			}
			if got := slices.Contains(e.ImportCheckHolders(), "tailscale"); got != c.want {
				t.Fatalf("holder %v, want %v (%v)", got, c.want, e.ImportCheckHolders())
			}
		})
	}
}

// The hold choice stands however the plugin stopped answering: stopped, or
// an update waiting for a new approval. Removing the plugin ends it.
func TestImportCheckHoldWhileNotRunning(t *testing.T) {
	ls, pub := newListServer(t)
	e, _ := newEngine(t, ls, pub)
	m := mux(e)
	publish := func(version string, seq uint64, hosts []string) {
		ls.publishWith(version, []byte("chk"+version), seq, func(man map[string]any) {
			man["min_app_version"] = "1.3.0"
			man["access"] = map[string]any{"hosts": hosts, "folders": []string{}, "actions": []string{"sources.import-check"}}
		})
	}
	holds := func(want bool, when string) {
		t.Helper()
		if got := slices.Contains(e.ImportCheckHolders(), "tailscale"); got != want {
			t.Fatalf("%s: holder %v, want %v", when, got, want)
		}
	}
	publish("1.0.0", 2, []string{"controlplane.tailscale.com"})
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
	callBody(t, m, "POST", "/api/v1/plugins/tailscale/approve", `{"folders":{},"import_check_hold":true}`, http.StatusOK)
	call(t, m, "POST", "/api/v1/plugins/tailscale/stop", http.StatusOK)
	holds(true, "stopped")
	publish("1.1.0", 3, []string{"controlplane.tailscale.com", "example.com"})
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusUnprocessableEntity)
	holds(true, "update waiting for approval")
	call(t, m, "DELETE", "/api/v1/plugins/tailscale", http.StatusOK)
	holds(false, "removed")
}
