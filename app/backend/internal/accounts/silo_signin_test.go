package accounts

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// fakeSilo answers Silo's own sign-in API the way Silo does: problem JSON
// for refusals, a bearer session that logout ends.
func fakeSilo(t *testing.T, logouts *atomic.Int32) *httptest.Server {
	m := http.NewServeMux()
	problem := func(w http.ResponseWriter, code int, kind, detail string) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"type": siloProblems + kind, "status": code, "detail": detail})
	}
	m.HandleFunc("POST /api/v2/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Username, Password string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		switch {
		case b.Username == "mum" && b.Password == "right":
			_, _ = w.Write([]byte(`{"access_token":"jwt-1","refresh_token":"r","expires_in":3600,"user":{"id":"42","username":"Mum","role":"user"}}`))
		case b.Username == "off":
			problem(w, 403, "permission_denied", "User account is disabled.")
		case b.Username == "proxy":
			// A firewall page in front of Silo: not Silo's own refusal.
			http.Error(w, "<html>Forbidden</html>", 403)
		default:
			problem(w, 401, "invalid_token", "Invalid username or password.")
		}
	})
	m.HandleFunc("GET /api/v2/system/info", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"server_version":"0.9.0","api_major":2}`))
	})
	m.HandleFunc("POST /api/v2/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer jwt-1" {
			logouts.Add(1)
		}
		w.WriteHeader(204)
	})
	s := httptest.NewServer(webserver.RecordRouteHits(m))
	t.Cleanup(s.Close)
	return s
}

// route: POST /api/v1/auth/media-server/{kind}
func TestSiloSignIn(t *testing.T) {
	var logouts atomic.Int32
	silo := fakeSilo(t, &logouts)
	f := gated(t, Options{})
	own := ownerOf(t, f)
	login := func(name, pass string) (*http.Client, int, string) {
		c := client(t)
		b, _ := json.Marshal(map[string]string{"name": name, "password": pass})
		resp, out := call(t, c, "POST", f.srv.URL+"/api/v1/auth/media-server/silo", string(b), nil)
		return c, resp.StatusCode, out
	}
	if _, code, _ := login("mum", "right"); code != 404 {
		t.Fatalf("while off: %d", code)
	}
	if resp, out := own.do(t, f, "PUT", "/api/v1/auth/settings", `{"silo":{"on":true,"url":"`+silo.URL+`/","join":"everyone"},"confirm_everyone":true}`); resp.StatusCode != 200 {
		t.Fatalf("turn on: %d %s", resp.StatusCode, out)
	}
	if _, out := own.do(t, f, "GET", "/api/v1/auth/settings", ""); !strings.Contains(out, `"silo":{"on":true`) {
		t.Fatalf("settings: %s", out)
	}
	if _, code, _ := login("mum", "wrong"); code != 401 {
		t.Fatalf("wrong password: %d", code)
	}
	if _, code, out := login("off", "right"); code != 403 || !strings.Contains(out, "turned off on the Silo server") {
		t.Fatalf("turned off on Silo: %d %s", code, out)
	}
	if _, code, out := login("proxy", "x"); code != 403 || !strings.Contains(out, "Silo server refused") {
		t.Fatalf("proxy 403: %d %s", code, out)
	}
	c, code, _ := login("mum", "right")
	if code != 200 {
		t.Fatalf("sign-in: %d", code)
	}
	if _, me := call(t, c, "GET", f.srv.URL+"/api/v1/auth/me", "", nil); !strings.Contains(me, `"name":"Mum"`) || !strings.Contains(me, `"role":"member"`) {
		t.Fatalf("me: %s", me)
	}
	if logouts.Load() != 1 {
		t.Fatalf("Silo session not ended: %d", logouts.Load())
	}
	// The same Silo account signs in as the same person.
	if _, code, _ := login("mum", "right"); code != 200 {
		t.Fatalf("second sign-in: %d", code)
	}
	_, list := own.do(t, f, "GET", "/api/v1/users", "")
	if strings.Count(list, `"role":"member"`) != 1 || strings.Count(list, `{"provider":"silo","name":"Mum"}`) != 1 {
		t.Fatalf("users: %s", list)
	}
}

// route: POST /api/v1/auth/media-server/{kind}/test
func TestSiloSignInAddressTest(t *testing.T) {
	var logouts atomic.Int32
	silo := fakeSilo(t, &logouts)
	f := gated(t, Options{})
	own := ownerOf(t, f)
	if _, out := own.do(t, f, "POST", "/api/v1/auth/media-server/silo/test", `{"url":"`+silo.URL+`"}`); !strings.Contains(out, `"ok":true`) || !strings.Contains(out, `"version":"0.9.0"`) {
		t.Fatalf("silo test: %s", out)
	}
	jf := fakeMediaServer(t, &logouts) // no Silo API there
	if _, out := own.do(t, f, "POST", "/api/v1/auth/media-server/silo/test", `{"url":"`+jf.URL+`"}`); !strings.Contains(out, `"ok":false`) || !strings.Contains(out, "does not look like Silo") {
		t.Fatalf("jellyfin as silo: %s", out)
	}
}

func TestSiloRefusals(t *testing.T) {
	disabled := []byte(`{"type":"` + siloProblems + `permission_denied","detail":"User account is disabled."}`)
	if !siloOff(403, disabled) || !siloRefused(403, disabled) {
		t.Fatal("disabled account")
	}
	if siloOff(403, []byte(`<html>account is disabled</html>`)) || siloRefused(403, []byte(`Forbidden`)) {
		t.Fatal("a page that is not Silo's counts as Silo's refusal")
	}
	if siloRefused(401, disabled) {
		t.Fatal("401 is a wrong password")
	}
}

// route: POST /api/v1/auth/setup/link/{kind}
//
// During first-run setup a Silo admin's sign-in links the owner and makes
// HolyArrs a full-access key on Silo for the Connect step; a non-admin is
// turned away, and every Silo session is ended.
func TestSetupLinkSilo(t *testing.T) {
	var logouts, keys atomic.Int32
	m := http.NewServeMux()
	m.HandleFunc("POST /api/v2/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Username, Password string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		switch {
		case b.Password != "right":
			w.WriteHeader(401)
		case b.Username == "boss":
			_, _ = w.Write([]byte(`{"access_token":"jwt-a","user":{"id":"1","username":"Boss","role":"admin"}}`))
		default:
			_, _ = w.Write([]byte(`{"access_token":"jwt-u","user":{"id":"2","username":"Kid","role":"user"}}`))
		}
	})
	m.HandleFunc("GET /api/v2/system/info", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"server_version":"test","api_major":2}`))
	})
	m.HandleFunc("POST /api/v2/api-keys", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Label  string   `json:"label"`
			Scopes []string `json:"scopes"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		if r.Header.Get("Authorization") != "Bearer jwt-a" || b.Label != "HolyArrs" || len(b.Scopes) != 0 {
			w.WriteHeader(403)
			return
		}
		keys.Add(1)
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"id":"k1","key":"sa_full","label":"HolyArrs","scopes":[]}`))
	})
	m.HandleFunc("POST /api/v2/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer jwt-") {
			logouts.Add(1)
		}
		w.WriteHeader(204)
	})
	silo := httptest.NewServer(m)
	t.Cleanup(silo.Close)

	f := gated(t, Options{})
	own := ownerOf(t, f)
	body := func(name, pass string) string {
		b, _ := json.Marshal(map[string]string{"url": silo.URL, "name": name, "password": pass})
		return string(b)
	}
	if resp, out := own.do(t, f, "POST", "/api/v1/auth/setup/link/silo", body("boss", "wrong")); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d %s", resp.StatusCode, out)
	}
	if resp, out := own.do(t, f, "POST", "/api/v1/auth/setup/link/silo", body("kid", "right")); resp.StatusCode != http.StatusForbidden || !strings.Contains(out, "admin account") {
		t.Fatalf("not an admin: %d %s", resp.StatusCode, out)
	}
	if _, err := f.a.MediaSignInKey(context.Background(), ProviderSilo, silo.URL); err == nil || keys.Load() != 0 {
		t.Fatal("a key was made for a non-admin")
	}
	if resp, out := own.do(t, f, "POST", "/api/v1/auth/setup/link/silo", body("boss", "right")); resp.StatusCode != http.StatusOK || !strings.Contains(out, `"name":"Boss"`) {
		t.Fatalf("link: %d %s", resp.StatusCode, out)
	}
	if _, out := own.do(t, f, "GET", "/api/v1/auth/media-link", ""); !strings.Contains(out, `"provider":"silo"`) {
		t.Fatalf("links: %s", out)
	}
	if k, err := f.a.MediaSignInKey(context.Background(), ProviderSilo, silo.URL+"/"); err != nil || k != "sa_full" {
		t.Fatalf("kept key %q %v", k, err)
	}
	if logouts.Load() != 2 {
		t.Fatalf("Silo sessions ended: %d", logouts.Load())
	}
}

// Another app on the address (here one that answers 401 to everything) is
// named as not Silo, not as a wrong password.
func TestSetupLinkSiloOtherApp(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
	}))
	t.Cleanup(other.Close)
	f := gated(t, Options{})
	own := ownerOf(t, f)
	b, _ := json.Marshal(map[string]string{"url": other.URL, "name": "boss", "password": "right"})
	resp, out := own.do(t, f, "POST", "/api/v1/auth/setup/link/silo", string(b))
	if resp.StatusCode != http.StatusBadGateway || !strings.Contains(out, "did not answer like Silo") {
		t.Fatalf("other app: %d %s", resp.StatusCode, out)
	}
}
