package plugins_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Funnel switch (#1604) writes or removes the plugin's funnel file,
// restarts a running plugin, and the status passes the plugin's report on.
func TestTailscaleFunnelSwitch(t *testing.T) {
	ls, pub := newListServer(t)
	e, run := newEngine(t, ls, pub)
	m := mux(e)
	send := func(body string, want int) {
		t.Helper()
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/plugins/tailscale/remote/funnel", strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s = %d %s, want %d", body, rec.Code, rec.Body, want)
		}
	}
	send(`{"on":true}`, http.StatusNotFound) // not installed: no remote access
	call(t, m, "POST", "/api/v1/plugins/tailscale/install", http.StatusOK)
	data := run.Starts[0].DataDir
	file := filepath.Join(data, "funnel")
	if st := call(t, m, "GET", "/api/v1/plugins/tailscale/remote/status", http.StatusOK); st["funnel_wanted"] != false {
		t.Fatalf("off by default: %v", st)
	}
	for _, bad := range []string{``, `{}`, `{"on":"yes"}`, `{"on":1}`} {
		send(bad, http.StatusBadRequest)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("a bad request wrote the switch")
	}
	starts := len(run.Starts)
	send(`{"on":true}`, http.StatusOK)
	if b, err := os.ReadFile(file); err != nil || strings.TrimSpace(string(b)) != "on" {
		t.Fatalf("funnel file: %q %v", b, err)
	}
	if len(run.Starts) != starts+1 {
		t.Fatalf("running plugin not restarted: %d starts", len(run.Starts))
	}
	body := `{"state":"connected","funnel":"not_allowed","funnel_error":"Funnel not available","https":true}`
	if err := os.WriteFile(filepath.Join(data, "status.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	st := call(t, m, "GET", "/api/v1/plugins/tailscale/remote/status", http.StatusOK)
	if st["funnel_wanted"] != true || st["funnel"] != "not_allowed" || st["funnel_error"] != "Funnel not available" || st["https"] != true {
		t.Fatalf("status: %v", st)
	}
	send(`{"on":false}`, http.StatusOK)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("off left the file")
	}
	send(`{"on":false}`, http.StatusOK) // off twice is fine
}
