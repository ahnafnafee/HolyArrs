package accounts

import (
	"net/http"
	"strings"
	"testing"
)

// route: POST /api/v1/auth/setup/hide-card
func TestHideSetupCardUntilRestart(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	if resp, out := own.do(t, f, http.MethodPost, "/api/v1/auth/setup/done?skipped=1", ``); resp.StatusCode != http.StatusOK {
		t.Fatalf("setup done: %d %s", resp.StatusCode, out)
	}
	if _, me := own.do(t, f, "GET", "/api/v1/auth/me", ""); !strings.Contains(me, `"setup_skipped":true`) {
		t.Fatalf("before hide: %s", me)
	}
	ana := join(t, f, invite(t, f, own, `{"role":"member"}`), "ana")
	if resp, _ := ana.do(t, f, http.MethodPost, "/api/v1/auth/setup/hide-card", ``); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("member hide: %d", resp.StatusCode)
	}
	if resp, out := own.do(t, f, http.MethodPost, "/api/v1/auth/setup/hide-card", ``); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("hide: %d %s", resp.StatusCode, out)
	}
	if _, me := own.do(t, f, "GET", "/api/v1/auth/me", ""); !strings.Contains(me, `"setup_skipped":false`) {
		t.Fatalf("after hide: %s", me)
	}
	// A restart is a new Auth over the same database: the card is back.
	f2 := gatedOn(t, f.s, Options{})
	again := signIn(t, f2, "luis")
	if _, me := again.do(t, f2, "GET", "/api/v1/auth/me", ""); !strings.Contains(me, `"setup_skipped":true`) {
		t.Fatalf("after restart: %s", me)
	}
}
