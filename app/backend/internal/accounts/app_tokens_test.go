package accounts

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// newAppToken asks for an app sign-in as p and returns its id and value.
func newAppToken(t *testing.T, f *fixture, p person, device string) (int64, string) {
	t.Helper()
	resp, out := p.do(t, f, "POST", "/api/v1/auth/app-tokens", `{"device":"`+device+`"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("app token: %d %s", resp.StatusCode, out)
	}
	var v struct {
		ID    int64  `json:"id"`
		Token string `json:"token"`
	}
	jsonOf(t, out, &v)
	return v.ID, v.Token
}

func appCall(t *testing.T, f *fixture, tok, method, path string) int {
	t.Helper()
	resp, _ := call(t, client(t), method, f.srv.URL+path, "{}", map[string]string{"Authorization": "Bearer " + tok})
	return resp.StatusCode
}

// route: POST /api/v1/auth/app-tokens
// route: GET /api/v1/auth/app-tokens
// An app sign-in works for members, never rotates, and reaches only the
// everyday routes, even for the owner (#1676).
func TestAppTokenEverydayRoutesOnly(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	ana := join(t, f, invite(t, f, own, `{}`), "ana")
	_, ownTok := newAppToken(t, f, own, "Owner TV")
	_, anaTok := newAppToken(t, f, ana, "Ana iPhone")
	if !strings.HasPrefix(anaTok, keyPrefix) {
		t.Fatalf("token %q", anaTok)
	}
	for _, tok := range []string{ownTok, anaTok} {
		if c := appCall(t, f, tok, "GET", "/api/v1/titles"); c != 200 {
			t.Fatalf("everyday route: %d", c)
		}
		if c := appCall(t, f, tok, "GET", "/api/v1/auth/me"); c != 200 {
			t.Fatalf("me: %d", c)
		}
		for _, bad := range [][2]string{
			{"POST", "/api/v1/titles"}, // library management
			{"GET", "/api/v1/auth/settings"}, {"PUT", "/api/v1/auth/settings"},
			{"GET", "/api/v1/users"}, {"POST", "/api/v1/users/invites"},
			{"GET", "/api/v1/auth/keys"}, {"POST", "/api/v1/auth/keys"},
			{"POST", "/api/v1/auth/app-tokens"}, {"GET", "/api/v1/auth/app-tokens"},
			{"POST", "/api/v1/auth/password"}, {"GET", "/api/v1/auth/sessions"},
			{"GET", "/api/v1/not-in-the-table"},
		} {
			if c := appCall(t, f, tok, bad[0], bad[1]); c != 403 {
				t.Errorf("%s %s: %d, want 403", bad[0], bad[1], c)
			}
		}
	}
	// The same value keeps working an hour (and a day) later: no rotation.
	f.clock.add(25 * time.Hour)
	if c := appCall(t, f, anaTok, "GET", "/api/v1/titles"); c != 200 {
		t.Fatalf("after a day: %d", c)
	}
	// X-Api-Key works too; a wrong token is a plain 401.
	if resp, _ := call(t, client(t), "GET", f.srv.URL+"/api/v1/titles", "", map[string]string{APIKeyHeader: anaTok}); resp.StatusCode != 200 {
		t.Fatalf("header: %d", resp.StatusCode)
	}
	if c := appCall(t, f, keyPrefix+"nope", "GET", "/api/v1/titles"); c != 401 {
		t.Fatalf("wrong token: %d", c)
	}
	// Stored only as a hash, and kept out of Settings > API keys.
	var n int
	_ = f.s.Read().QueryRow("SELECT COUNT(*) FROM api_keys WHERE hash = ? OR hash = ?", anaTok, ownTok).Scan(&n)
	if n != 0 {
		t.Fatal("token stored in plain text")
	}
	if _, out := own.do(t, f, "GET", "/api/v1/auth/keys", ""); strings.Contains(out, "Owner TV") {
		t.Fatalf("app sign-in listed as an API key: %s", out)
	}
	if _, out := ana.do(t, f, "GET", "/api/v1/auth/app-tokens", ""); !strings.Contains(out, "Ana iPhone") || strings.Contains(out, anaTok) {
		t.Fatalf("list: %s", out)
	}
}

// The route rule never opens a route an everyday person could not use or a
// read/write key could not reach.
func TestAppRouteRule(t *testing.T) {
	for pattern, need := range RoutePerms {
		if !appRoute(pattern) {
			continue
		}
		if appSelfRoutes[pattern] {
			continue
		}
		if !appPerms[need] {
			t.Errorf("%s opened with %s", pattern, need)
		}
		if sc := RouteScope(pattern); sc == webserver.ScopeAdmin || sc == webserver.ScopeControl || sc == webserver.ScopeMCP || sc == webserver.ScopeCompat {
			t.Errorf("%s opened with scope %s", pattern, sc)
		}
	}
	for _, p := range []string{"POST /api/v1/auth/password", "POST /api/v1/auth/keys", "POST /api/v1/auth/app-tokens", "GET /api/v1/users", "PUT /api/v1/auth/settings", "POST /api/v1/app/restart"} {
		if appRoute(p) {
			t.Errorf("%s open to app sign-ins", p)
		}
	}
	if !appRoute("GET /live") || !appRoute("POST /api/v1/asks") || !appRoute("POST /api/v1/asks/{id}/approve") {
		t.Error("everyday routes closed")
	}
}

// route: DELETE /api/v1/auth/app-tokens/{tid}
// route: DELETE /api/v1/users/{id}/app-tokens/{tid}
// route: GET /api/v1/users/{id}/app-tokens
// Every way an app sign-in ends.
func TestAppTokenEnds(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	ana := join(t, f, invite(t, f, own, `{}`), "ana")
	bob := join(t, f, invite(t, f, own, `{}`), "bob")
	anaID := userID(t, f, "ana")

	// Removed by the person; another member cannot remove it.
	id, tok := newAppToken(t, f, ana, "Phone")
	if resp, _ := bob.do(t, f, "DELETE", fmt.Sprintf("/api/v1/auth/app-tokens/%d", id), ""); resp.StatusCode != 404 {
		t.Fatalf("bob removed ana's: %d", resp.StatusCode)
	}
	if resp, _ := ana.do(t, f, "DELETE", fmt.Sprintf("/api/v1/auth/app-tokens/%d", id), ""); resp.StatusCode != 204 {
		t.Fatalf("remove: %d", resp.StatusCode)
	}
	if c := appCall(t, f, tok, "GET", "/api/v1/titles"); c != 401 {
		t.Fatalf("removed still works: %d", c)
	}

	// Removed by the owner; listed for them.
	id, tok = newAppToken(t, f, ana, "TV")
	if _, out := own.do(t, f, "GET", fmt.Sprintf("/api/v1/users/%d/app-tokens", anaID), ""); !strings.Contains(out, `"TV"`) {
		t.Fatalf("owner list: %s", out)
	}
	if resp, _ := own.do(t, f, "DELETE", fmt.Sprintf("/api/v1/users/%d/app-tokens/%d", anaID, id), ""); resp.StatusCode != 204 {
		t.Fatalf("owner remove: %d", resp.StatusCode)
	}
	if c := appCall(t, f, tok, "GET", "/api/v1/titles"); c != 401 {
		t.Fatalf("owner-removed still works: %d", c)
	}

	// Sign out everywhere ends it.
	_, tok = newAppToken(t, f, ana, "TV")
	if resp, _ := ana.do(t, f, "DELETE", "/api/v1/auth/sessions", ""); resp.StatusCode != 200 {
		t.Fatalf("sign out everywhere: %d", resp.StatusCode)
	}
	if c := appCall(t, f, tok, "GET", "/api/v1/titles"); c != 401 {
		t.Fatalf("after sign out everywhere: %d", c)
	}

	// Disabling the person ends it.
	_, tok = newAppToken(t, f, bob, "TV")
	if resp, _ := own.do(t, f, "PUT", fmt.Sprintf("/api/v1/users/%d", userID(t, f, "bob")), `{"state":"disabled"}`); resp.StatusCode != 200 {
		t.Fatalf("disable: %d", resp.StatusCode)
	}
	if c := appCall(t, f, tok, "GET", "/api/v1/titles"); c != 401 {
		t.Fatalf("disabled person's token works: %d", c)
	}
	// 90 days unused ends it; use keeps it alive.
	_, tok = newAppToken(t, f, ana, "TV")
	f.clock.add(80 * 24 * time.Hour)
	if c := appCall(t, f, tok, "GET", "/api/v1/titles"); c != 200 {
		t.Fatalf("day 80: %d", c)
	}
	f.clock.add(80 * 24 * time.Hour)
	if c := appCall(t, f, tok, "GET", "/api/v1/titles"); c != 200 {
		t.Fatalf("80 days after last use: %d", c)
	}
	f.clock.add(91 * 24 * time.Hour)
	if c := appCall(t, f, tok, "GET", "/api/v1/titles"); c != 401 {
		t.Fatalf("91 days unused: %d", c)
	}
}

// A password change ends every app sign-in of that person.
func TestAppTokenEndsOnPasswordChange(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	_, tok := newAppToken(t, f, own, "TV")
	resp, out := own.do(t, f, "POST", "/api/v1/auth/password", `{"current":"`+pw+`","new":"another long passphrase"}`)
	if resp.StatusCode/100 != 2 {
		t.Fatalf("password: %d %s", resp.StatusCode, out)
	}
	if c := appCall(t, f, tok, "GET", "/api/v1/titles"); c != 401 {
		t.Fatalf("after password change: %d", c)
	}
}

// Only a signed-in session with a fresh password may ask; never a key, and
// never a session whose password proof is old.
func TestAppTokenNeedsFreshSession(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	ana := join(t, f, invite(t, f, own, `{}`), "ana")
	_, tok := newAppToken(t, f, ana, "TV")
	resp, _ := call(t, client(t), "POST", f.srv.URL+"/api/v1/auth/app-tokens", `{"device":"x"}`, map[string]string{"Authorization": "Bearer " + tok})
	if resp.StatusCode != 403 {
		t.Fatalf("token made a token: %d", resp.StatusCode)
	}
	f.clock.add(time.Hour)
	if resp, out := ana.do(t, f, "POST", "/api/v1/auth/app-tokens", `{"device":"x"}`); resp.StatusCode != 403 || !strings.Contains(out, "reauth") {
		t.Fatalf("stale session: %d %s", resp.StatusCode, out)
	}
	// A plain API key can never carry the app scope.
	resp, out := own.do(t, f, "POST", "/api/v1/auth/keys", `{"label":"x","scopes":["app"]}`)
	if resp.StatusCode != 400 {
		t.Fatalf("key with app scope: %d %s", resp.StatusCode, out)
	}
}

// Each person may hold at most appMax app sign-ins.
func TestAppTokenLimit(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	for i := 0; i < appMax; i++ {
		newAppToken(t, f, own, fmt.Sprintf("D%d", i))
	}
	if resp, _ := own.do(t, f, "POST", "/api/v1/auth/app-tokens", `{"device":"one more"}`); resp.StatusCode != http.StatusConflict {
		t.Fatalf("limit: %d", resp.StatusCode)
	}
}
