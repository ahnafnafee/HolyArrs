package sources

import (
	"net/http"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
)

// A key typed for an arr side loses the whitespace around it before it goes
// into Prowlarr, and a side typed as only whitespace counts as no key.
func TestAddProwlarrBridgeTrimsTypedKeys(t *testing.T) {
	f := newFakeProwlarr(t)
	s, v := openStore(t)
	both := func(parts.Part) bool { return true }
	h := &Handlers{Store: s, Vault: v, OldApps: &fakeOldApps{canMake: true}, PartOn: both}
	rec := addProwlarrBridge(t, h, f.srv.URL, `,"keys":{"sonarr":" \tsk\n","radarr":"rk ","lidarr":"\nlk"}`)
	if rec.Code/100 != 2 {
		t.Fatalf("not added: %d %s", rec.Code, rec.Body)
	}
	got := map[string]bool{}
	f.mu.Lock()
	for _, a := range f.apps {
		fields, _ := a["fields"].([]any)
		for _, fl := range fields {
			if m, _ := fl.(map[string]any); m["name"] == "apiKey" {
				got[m["value"].(string)] = true
			}
		}
	}
	f.mu.Unlock()
	for _, k := range []string{"sk", "rk", "lk"} {
		if !got[k] {
			t.Errorf("key %q not sent trimmed: %v", k, got)
		}
	}

	f2 := newFakeProwlarr(t)
	have := &fakeOldApps{canMake: true, haveKeys: map[string]bool{"sonarr": true}}
	h2 := &Handlers{Store: s, Vault: v, OldApps: have, PartOn: both}
	rec = addProwlarrBridge(t, h2, f2.srv.URL, `,"keys":{"sonarr":" \n"}`)
	if rec.Code != http.StatusConflict {
		t.Errorf("blank typed key: %d %s, want 409", rec.Code, rec.Body)
	}
}
