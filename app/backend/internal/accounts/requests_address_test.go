package accounts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

var routeParam = regexp.MustCompile(`\{[^}]*\}`)

// openWithoutSignIn is all a visitor of the requests address reaches before
// signing in. A new route without sign-in fails here until someone decides:
// add it to this list, or to offRequestsAddress.
const openWithoutSignIn = `GET /api/v1/auth/invites/{token}
GET /api/v1/auth/oidc/callback
GET /api/v1/auth/state
GET /api/v1/languages/{code}/pack
GET /api/v1/plugin-page-files/{token}/{path...}
GET /api/v1/public/custom.css
GET /api/v1/public/languages
GET /api/v1/public/signin-art
GET /api/v1/public/signin-pic/t/p/{size}/{file}
GET /api/v1/public/theme-assets/{id}/{version}/{file...}
GET /healthz
GET /login
GET /ping
GET /plex-done
GET /readyz
POST /api/v1/auth/forward/login
POST /api/v1/auth/invites/{token}
POST /api/v1/auth/invites/{token}/media-server/{kind}
POST /api/v1/auth/invites/{token}/plex/finish
POST /api/v1/auth/invites/{token}/plex/start
POST /api/v1/auth/login
POST /api/v1/auth/login/two-factor
POST /api/v1/auth/media-server/{kind}
POST /api/v1/auth/oidc/finish
POST /api/v1/auth/oidc/start
POST /api/v1/auth/plex/finish
POST /api/v1/auth/plex/start`

func TestRequestsAddressOpenWithoutSignIn(t *testing.T) {
	// Every route of the app, as the structure check records them.
	table, err := os.ReadFile("../../tools/structurecheck/testdata/route-table.txt")
	if err != nil {
		t.Fatal(err)
	}
	var open []string
	for line := range strings.Lines(string(table)) {
		pattern, rest, ok := strings.Cut(line, " auth=")
		if !ok {
			continue
		}
		method, path, _ := strings.Cut(pattern, " ")
		path = strings.ReplaceAll(path, "media-server/{kind}", "media-server/jellyfin")
		r := httptest.NewRequest(method, routeParam.ReplaceAllString(path, "x"), nil)
		if (strings.HasPrefix(rest, "public ") || public(r) || aiPublic(r)) && !offRequestsAddress(r) {
			open = append(open, pattern)
		}
	}
	slices.Sort(open)
	if got := strings.Join(open, "\n"); got != openWithoutSignIn {
		t.Errorf("open without sign-in on the requests address:\n%s\nwant:\n%s", got, openWithoutSignIn)
	}
	for _, c := range []string{"POST /api/v1/auth/setup", "GET /api/v1/auth/setup/discover", "POST /api/v1/auth/setup/plex/start",
		"POST /api/v1/auth/owner-reset/code", "POST /api/v1/auth/owner-reset/finish", "POST /api/v1/sources/handoff",
		"GET /sonarr/api/v3/series", "POST /mcp", "POST /oauth/token", "GET /metrics",
		"GET /api/v1/ai/approvals", "POST /api/v1/ai/approvals/x"} {
		method, path, _ := strings.Cut(c, " ")
		if !offRequestsAddress(httptest.NewRequest(method, path, nil)) {
			t.Errorf("%s is open on the requests address", c)
		}
	}
}

// onRequests is f's app a second time, at the requests address.
func onRequests(t *testing.T, f *fixture) *fixture {
	t.Helper()
	m := http.NewServeMux()
	f.a.Routes(m)
	m.HandleFunc("GET /api/v1/home", okHandler)
	m.HandleFunc("GET /api/v1/downloaders", okHandler)
	srv := httptest.NewServer(OnRequestsAddress(f.a.Middleware(Gate(m))))
	t.Cleanup(srv.Close)
	return &fixture{srv: srv, a: f.a, s: f.s, clock: f.clock}
}

// The owner is a member there, for the pages and for the routes, and the
// owner again on the main address with the same session.
func TestRequestsAddressEveryoneIsAMember(t *testing.T) {
	f := setup(t, Options{})
	own := ownerOf(t, f)
	door := onRequests(t, f)
	if resp, out := own.do(t, door, "GET", "/api/v1/auth/me", ""); resp.StatusCode != 200 || !strings.Contains(out, `"role":"member"`) || strings.Contains(out, "manage_library") || strings.Contains(out, `"settings"`) || !strings.Contains(out, `"ask"`) {
		t.Fatalf("me: %d %s", resp.StatusCode, out)
	}
	if resp, _ := own.do(t, door, "GET", "/api/v1/home", ""); resp.StatusCode != 200 {
		t.Errorf("home: %d", resp.StatusCode)
	}
	f.a.envReset = true
	if _, out := own.do(t, door, "GET", "/api/v1/auth/state", ""); strings.Contains(out, "owner_reset") {
		t.Errorf("state offers the owner reset: %s", out)
	}
	for _, p := range []string{"/api/v1/users", "/api/v1/downloaders", "/api/v1/auth/keys", "/api/v1/auth/settings"} {
		if resp, _ := own.do(t, door, "GET", p, ""); resp.StatusCode != 403 {
			t.Errorf("%s as the owner: %d, want 403", p, resp.StatusCode)
		}
	}
	// A full API key gets no further.
	_, out := own.do(t, f, "POST", "/api/v1/auth/keys", `{"label":"all","scopes":["all"]}`)
	var k struct {
		Key string `json:"key"`
	}
	jsonOf(t, out, &k)
	if k.Key == "" {
		t.Fatalf("no key: %s", out)
	}
	if resp, _ := call(t, client(t), "GET", door.srv.URL+"/api/v1/downloaders", "", map[string]string{APIKeyHeader: k.Key}); resp.StatusCode != 403 {
		t.Errorf("full API key: %d, want 403", resp.StatusCode)
	}
	if resp, out := own.do(t, f, "GET", "/api/v1/auth/me", ""); resp.StatusCode != 200 || !strings.Contains(out, `"role":"owner"`) {
		t.Errorf("main address: %d %s", resp.StatusCode, out)
	}
}

// Every permission but the ones about a person's own requests is gone, for
// every role, and an open live stream is read by the same rule.
func TestRequestsAddressKeepsOnlyOwnAsks(t *testing.T) {
	r := httptest.NewRequest("GET", "/live", nil)
	var here *http.Request
	OnRequestsAddress(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { here = r })).ServeHTTP(httptest.NewRecorder(), r)
	for _, who := range []webserver.Caller{{Role: webserver.RoleOwner}, {Role: webserver.RoleAdmin, Perms: webserver.AllPerms},
		{Role: webserver.RoleMember, Perms: webserver.AllPerms}} {
		got := hereAs(here.Context(), who)
		for _, p := range append(slices.Clone(webserver.AllPerms), webserver.NeedUsers, webserver.NeedOwner) {
			if want := slices.Contains(ownAsks, p); got.Has(p) != want {
				t.Errorf("%s: %s = %v, want %v", who.Role, p, got.Has(p), want)
			}
		}
		if got.IsOwner() != (who.Role == webserver.RoleOwner) {
			t.Errorf("%s: IsOwner = %v", who.Role, got.IsOwner())
		}
		if same := hereAs(r.Context(), who); same.Role != who.Role {
			t.Errorf("%s changed on the main address", who.Role)
		}
	}
	f := setup(t, Options{})
	own := ownerOf(t, f)
	for on, want := range map[bool]bool{false: true, true: false} {
		h := f.a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if v, ok := f.a.LiveViewerNow(r); !ok || v.All != want || v.Approve != want {
				t.Errorf("live, requests address %v: %+v %v", on, v, ok)
			}
		}))
		if on {
			h = OnRequestsAddress(h)
		}
		srv := httptest.NewServer(h)
		own.do(t, &fixture{srv: srv}, "GET", "/live", "")
		srv.Close()
	}
}

// Nobody skips sign-in there, also not from a listed home network, with or
// without a trusted proxy in between.
func TestRequestsAddressNeverSkipsSignIn(t *testing.T) {
	f := setup(t, Options{TrustedProxies: []string{"10.9.9.9"}})
	ownerOf(t, f)
	nets, err := parseLocalNets([]string{"192.168.0.0/16"})
	if err != nil {
		t.Fatal(err)
	}
	f.a.localNets.Store(nets)
	f.a.skipLocal.Store(true)
	for _, c := range []struct{ name, peer, fwd string }{{"at home", "192.168.1.20:5000", ""}, {"through the proxy", "10.9.9.9:5000", "192.168.1.20"}} {
		ask := func(on bool) int {
			h := f.a.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
			if on {
				h = OnRequestsAddress(h)
			}
			r := httptest.NewRequest("GET", "http://192.168.1.5:6262/api/v1/titles", nil)
			r.RemoteAddr = c.peer
			if c.fwd != "" {
				r.Header.Set("X-Forwarded-For", c.fwd)
				r.Header.Set("X-Real-IP", c.fwd)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			return w.Code
		}
		if got := ask(false); got != 200 {
			t.Errorf("%s, main address: %d, want 200 (the test proves nothing otherwise)", c.name, got)
		}
		if got := ask(true); got != 401 {
			t.Errorf("%s, requests address: %d, want 401", c.name, got)
		}
	}
}

// The owner's Plex sign-in is also the app's: linked or unlinked at the
// requests address, both go together.
func TestRequestsAddressOwnersPlexLink(t *testing.T) {
	p := newPlexPeople(t)
	f := gated(t, Options{PlexURL: p.srv.URL, PlexAppURL: "https://app.example.test"})
	own := ownerOf(t, f)
	door := onRequests(t, f)
	app := func() string {
		v, _ := f.a.vault.Setting(context.Background(), settingsGroup, signInPrefix+keyPlexOwner)
		return v
	}
	if resp, out := own.do(t, door, "POST", "/api/v1/auth/plex/my-link/finish", p.start(t, door, own, anaPlex)); resp.StatusCode != 200 || app() != anaPlex {
		t.Fatalf("link: %d %s, the app's own is kept: %v", resp.StatusCode, out, app() != "")
	}
	if resp, _ := own.do(t, door, "DELETE", "/api/v1/auth/plex/my-link", ""); resp.StatusCode != 204 || app() != "" {
		t.Fatalf("unlink: %d, the app's own is still kept: %v", resp.StatusCode, app() != "")
	}
}
