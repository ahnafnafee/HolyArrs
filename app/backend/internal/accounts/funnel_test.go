package accounts

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// The plugin's https header turns AI sign-in addresses into https, but only
// with the plugin's live mark (#1604). Before, every visit through the
// Tailscale plugin got http:// addresses, which cloud AI apps refuse.
func TestPluginHTTPSOnlyWithMark(t *testing.T) {
	mark := testMark(t)
	a := &Auth{hosts: map[string]bool{"localhost": true}}
	for _, c := range []struct {
		name, mark, proto, origin string
		want                      string
	}{
		{"marked https", mark, "https", "", "https://holyarrs.tail1.ts.net"},
		{"marked, any case", mark, "HTTPS", "", "https://holyarrs.tail1.ts.net"},
		{"marked plain (port 80 fallback)", mark, "", "", "http://holyarrs.tail1.ts.net"},
		{"wrong mark", "forged-mark-000000", "https", "", "http://holyarrs.tail1.ts.net"},
		{"no mark", "", "https", "", "http://holyarrs.tail1.ts.net"},
		{"browser page says http", mark, "https", "http://holyarrs.tail1.ts.net", "http://holyarrs.tail1.ts.net"},
	} {
		r := markedReq("GET", "/.well-known/oauth-authorization-server", c.mark)
		if c.mark == "" {
			r.Header.Del(PluginProxyHeader)
		}
		if c.proto != "" {
			r.Header.Set(PluginProtoHeader, c.proto)
		}
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if got := a.aiOrigin(r); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func funnelReq(method, path, mark string) *http.Request {
	r := markedReq(method, path, mark)
	r.Header.Set(PluginFunnelHeader, "1")
	r.Header.Set(PluginProtoHeader, "https")
	r.Header.Set(PluginPeerHeader, "203.0.113.9")
	return r
}

// Behind the plugin's own allowlist, HolyArrs refuses again everything from
// the internet but the AI routes.
func TestFunnelWall(t *testing.T) {
	mark := testMark(t)
	var reached []string
	h := FunnelWall(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = append(reached, r.Method+" "+r.URL.Path) }))
	pass := [][2]string{{"POST", "/mcp"}, {"GET", "/mcp"}, {"DELETE", "/api/v1/mcp"}, {"POST", "/api/v1/mcp"},
		{"GET", "/.well-known/oauth-authorization-server"}, {"GET", "/.well-known/oauth-protected-resource/mcp"},
		{"POST", "/oauth/register"}, {"POST", "/oauth/token"}}
	for _, c := range pass {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, funnelReq(c[0], c[1], mark))
		if w.Code == 404 {
			t.Errorf("%s %s refused", c[0], c[1])
		}
	}
	n := len(reached)
	for _, c := range [][2]string{{"GET", "/oauth/authorize"}, {"GET", "/login"}, {"GET", "/ai"}, {"GET", "/"},
		{"POST", "/api/v1/auth/login"}, {"POST", "/api/v1/auth/setup"}, {"POST", "/api/v1/auth/ai-connect"},
		{"GET", "/api/v1/settings"}, {"GET", "/api/v3/series"}, {"GET", "/api/v1/series"}, {"GET", "/healthz"},
		{"PUT", "/mcp"}, {"GET", "/mcp/"}, {"GET", "/api%2fv1%2fmcp"}, {"GET", "/assets/app.js"}, {"GET", "/api/v1/public/signin-art"}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, funnelReq(c[0], c[1], mark))
		if w.Code != 404 {
			t.Errorf("%s %s from the internet: %d", c[0], c[1], w.Code)
		}
	}
	// A funnel header without the live mark shuts its sender out, even on /mcp.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, funnelReq("POST", "/mcp", "forged-mark-000000"))
	if w.Code != 404 {
		t.Errorf("unmarked funnel visit: %d", w.Code)
	}
	if len(reached) != n {
		t.Errorf("refused visits reached HolyArrs: %v", reached[n:])
	}
	// Tailnet visits are untouched.
	w = httptest.NewRecorder()
	h.ServeHTTP(w, markedReq("GET", "/login", mark))
	if w.Code == 404 {
		t.Error("tailnet visit refused")
	}
}

// A visit from the internet never counts as local or known, and its limit
// key is the visitor's own address.
func TestFunnelNeverLocal(t *testing.T) {
	mark := testMark(t)
	a := &Auth{hosts: map[string]bool{"localhost": true}}
	a.skipLocal.Store(true)
	r := funnelReq("GET", "/mcp", mark)
	if a.strictLocal(r) || a.localPeer(r) {
		t.Error("internet visit counted as local")
	}
	if k, sure := a.clientKeySure(r); k != "ip:203.0.113.9" || !sure {
		t.Errorf("limit key %q sure=%v", k, sure)
	}
	r2 := funnelReq("GET", "/mcp", mark)
	r2.Header.Set(PluginPeerHeader, "198.51.100.4")
	if k, _ := a.clientKeySure(r2); k == "ip:203.0.113.9" {
		t.Error("two internet visitors share one limit")
	}
}

// From the internet only an AI key opens the AI connection: a full API key
// is refused, and works as before on the tailnet.
func TestFunnelAIKeysOnly(t *testing.T) {
	f := setup(t, Options{})
	turnAIOn(t, f)
	mark := testMark(t)
	m := http.NewServeMux()
	f.a.Routes(m)
	f.srv.Config.Handler = FunnelWall(f.a.Middleware(mcpEcho(webserver.RecordRouteHits(m))))
	own := ownerOf(t, f)
	key := func(body string) string {
		_, out := own.do(t, f, "POST", "/api/v1/auth/keys", body)
		var k struct {
			Key string `json:"key"`
		}
		jsonOf(t, out, &k)
		if k.Key == "" {
			t.Fatalf("no key: %s", out)
		}
		return k.Key
	}
	full, ai := key(`{"label":"script","scopes":["all"]}`), key(`{"label":"claude","scopes":["mcp"]}`)
	host := strings.TrimPrefix(f.srv.URL, "http://")
	do := func(k string, internet bool, bearer bool) int {
		h := map[string]string{PluginProxyHeader: mark, PluginPeerHeader: "203.0.113.9", PluginNameHeader: host}
		if internet {
			h[PluginFunnelHeader] = "1"
		}
		if bearer {
			h["Authorization"] = "Bearer " + k
		} else {
			h[APIKeyHeader] = k
		}
		resp, _ := call(t, &http.Client{}, "POST", f.srv.URL+"/mcp", `{}`, h)
		return resp.StatusCode
	}
	for _, c := range []struct {
		name     string
		k        string
		internet bool
		bearer   bool
		want     int
	}{
		{"AI key, internet", ai, true, true, 200},
		{"full key as bearer, internet", full, true, true, 401},
		{"full key in header, internet", full, true, false, 401},
		{"full key, tailnet", full, false, false, 200},
		{"AI key, tailnet", ai, false, true, 200},
	} {
		if got := do(c.k, c.internet, c.bearer); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	// The 401 from the internet points at https sign-in addresses.
	h := map[string]string{PluginProxyHeader: mark, PluginPeerHeader: "203.0.113.9", PluginFunnelHeader: "1", PluginProtoHeader: "https"}
	resp, _ := call(t, &http.Client{}, "POST", f.srv.URL+"/mcp", `{}`, h)
	if wa := resp.Header.Get("WWW-Authenticate"); resp.StatusCode != 401 || !strings.Contains(wa, `resource_metadata="https://`) {
		t.Errorf("no key from the internet: %d %q", resp.StatusCode, wa)
	}
}
