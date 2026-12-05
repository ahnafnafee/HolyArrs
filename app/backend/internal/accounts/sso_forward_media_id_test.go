package accounts

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

const mediaIDHeader = "Remote-Jellyfin-Id"

// Jellyfin stores a user id as 32 lowercase hex characters, no dashes.
const (
	mumID = "0a1b2c3d4e5f60718293a4b5c6d7e8f9"
	dadID = "ffeeddccbbaa99887766554433221100"
)

func forwardMediaOptions(header string) Options {
	o := forwardOptions(true)
	o.SSO.Forward.MediaIDHeader = header
	return o
}

func forwardAs(t *testing.T, f *fixture, subject, mediaID string) (int, string) {
	t.Helper()
	h := map[string]string{"Remote-User": subject}
	if mediaID != "" {
		h[mediaIDHeader] = mediaID
	}
	resp, body := call(t, client(t), "POST", f.srv.URL+"/api/v1/auth/forward/login", "", h)
	return resp.StatusCode, body
}

func countAny(t *testing.T, f *fixture, q string, args ...any) (n int) {
	t.Helper()
	if err := f.a.s.Read().QueryRowContext(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// jellyfinLinkUser is the user a Jellyfin id is linked to, 0 when none.
func jellyfinLinkUser(t *testing.T, f *fixture, id string) (u int64) {
	t.Helper()
	err := f.a.s.Read().QueryRowContext(context.Background(), "SELECT user_id FROM user_links WHERE provider = 'jellyfin' AND external_id = ?", id).Scan(&u)
	if err != nil && err != sql.ErrNoRows {
		t.Fatal(err)
	}
	return u
}

func forwardLinkUser(t *testing.T, f *fixture, subject string) (u int64) {
	t.Helper()
	err := f.a.s.Read().QueryRowContext(context.Background(), "SELECT user_id FROM sso_links WHERE kind = 'forward_auth' AND subject = ?", subject).Scan(&u)
	if err != nil && err != sql.ErrNoRows {
		t.Fatal(err)
	}
	return u
}

// idMediaServer is a Jellyfin that knows "mum" (password "right") under the
// given user id, written exactly as the server sends it.
func idMediaServer(t *testing.T, id string) *httptest.Server {
	m := http.NewServeMux()
	m.HandleFunc("POST /Users/AuthenticateByName", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Username, Pw string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b.Username != "mum" || b.Pw != "right" {
			http.Error(w, "no", 401)
			return
		}
		_, _ = w.Write([]byte(`{"User":{"Id":"` + id + `","Name":"Mum","Policy":{"IsDisabled":false}},"AccessToken":"tok"}`))
	})
	m.HandleFunc("POST /Sessions/Logout", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	s := httptest.NewServer(m)
	t.Cleanup(s.Close)
	return s
}

func TestForwardAuthMediaID(t *testing.T) {
	users := func(f *fixture) int { return countAny(t, f, "SELECT count(*) FROM users") }

	t.Run("c: new person gets the Jellyfin link too", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		ownerOf(t, f)
		if code, body := forwardAs(t, f, "Mum", mumID); code != 200 {
			t.Fatalf("join: %d %s", code, body)
		}
		u := forwardLinkUser(t, f, "Mum")
		if u == 0 || jellyfinLinkUser(t, f, mumID) != u {
			t.Fatalf("jellyfin link missing: sso user %d, link user %d", u, jellyfinLinkUser(t, f, mumID))
		}
	})

	t.Run("a: existing proxy person gets the id added", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		ownerOf(t, f)
		forwardAs(t, f, "Mum", "") // joined before the id was sent
		u := forwardLinkUser(t, f, "Mum")
		if jellyfinLinkUser(t, f, mumID) != 0 {
			t.Fatal("link existed before backfill")
		}
		if code, _ := forwardAs(t, f, "Mum", mumID); code != 200 {
			t.Fatal("sign-in refused")
		}
		if jellyfinLinkUser(t, f, mumID) != u || users(f) != 2 {
			t.Fatalf("backfill failed: link user %d want %d, users %d", jellyfinLinkUser(t, f, mumID), u, users(f))
		}
	})

	t.Run("b: Jellyfin page person later comes through the proxy", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		own := ownerOf(t, f)
		ms := idMediaServer(t, mumID)
		own.do(t, f, "PUT", "/api/v1/auth/settings", `{"jellyfin":{"on":true,"url":"`+ms.URL+`","join":"everyone"},"confirm_everyone":true}`)
		resp, out := call(t, client(t), "POST", f.srv.URL+"/api/v1/auth/media-server/jellyfin", `{"name":"mum","password":"right"}`, nil)
		if resp.StatusCode != 200 {
			t.Fatalf("jellyfin sign-in: %d %s", resp.StatusCode, out)
		}
		u := jellyfinLinkUser(t, f, mumID)
		before := users(f)
		if code, body := forwardAs(t, f, "Mum", mumID); code != 200 {
			t.Fatalf("proxy sign-in: %d %s", code, body)
		}
		if users(f) != before || forwardLinkUser(t, f, "Mum") != u {
			t.Fatalf("second account made: users %d->%d, proxy user %d want %d", before, users(f), forwardLinkUser(t, f, "Mum"), u)
		}
	})

	t.Run("reverse: proxy person later uses the Jellyfin page", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		own := ownerOf(t, f)
		ms := idMediaServer(t, mumID)
		own.do(t, f, "PUT", "/api/v1/auth/settings", `{"jellyfin":{"on":true,"url":"`+ms.URL+`","join":"everyone"},"confirm_everyone":true}`)
		forwardAs(t, f, "Mum", mumID)
		u, before := forwardLinkUser(t, f, "Mum"), users(f)
		resp, out := call(t, client(t), "POST", f.srv.URL+"/api/v1/auth/media-server/jellyfin", `{"name":"mum","password":"right"}`, nil)
		if resp.StatusCode != 200 || users(f) != before || jellyfinLinkUser(t, f, mumID) != u {
			t.Fatalf("jellyfin page made another account: %d %s users %d->%d", resp.StatusCode, out, before, users(f))
		}
	})

	t.Run("rename: a person who already has a proxy link keeps it, the new name is refused", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		ownerOf(t, f)
		forwardAs(t, f, "Mum", mumID)
		u := forwardLinkUser(t, f, "Mum")
		if code, _ := forwardAs(t, f, "mum", mumID); code != 403 {
			t.Fatalf("renamed sign-in: %d, want 403", code)
		}
		if forwardLinkUser(t, f, "Mum") != u || forwardLinkUser(t, f, "mum") != 0 || users(f) != 2 {
			t.Fatal("rename moved or split the person")
		}
	})

	t.Run("id already linked to someone else: refused, both left alone", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		ownerOf(t, f)
		forwardAs(t, f, "Mum", mumID)
		forwardAs(t, f, "Dad", "")
		mum, dad := forwardLinkUser(t, f, "Mum"), forwardLinkUser(t, f, "Dad")
		if code, _ := forwardAs(t, f, "Dad", mumID); code != 403 {
			t.Fatalf("Dad's name with Mum's id: %d, want 403", code)
		}
		if jellyfinLinkUser(t, f, mumID) != mum || forwardLinkUser(t, f, "Dad") != dad || users(f) != 3 {
			t.Fatal("conflicting id moved or merged people")
		}
		if countAny(t, f, "SELECT count(*) FROM user_links WHERE user_id = ?", dad) != 0 {
			t.Fatal("Dad got a link he must not have")
		}
	})

	t.Run("header absent: unchanged behaviour", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		ownerOf(t, f)
		forwardAs(t, f, "Mum", "")
		if countAny(t, f, "SELECT count(*) FROM user_links") != 0 {
			t.Fatal("link made without an id")
		}
	})

	t.Run("option off: the header is ignored", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(""))
		ownerOf(t, f)
		forwardAs(t, f, "Mum", mumID)
		if countAny(t, f, "SELECT count(*) FROM user_links") != 0 {
			t.Fatal("header honoured while the option is off")
		}
	})

	t.Run("untrusted peer or bad header: no id used", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		ownerOf(t, f)
		forwardAs(t, f, "Mum", "")
		u := forwardLinkUser(t, f, "Mum")
		for _, bad := range []string{"a,b", strings.Repeat("x", 101), "junk", "abc123", strings.Repeat("g", 32), mumID + "0", "ab-" + mumID[2:]} {
			if code, _ := forwardAs(t, f, "Mum", bad); code == 200 { // 403, or 429 once refusals pile up
				t.Fatalf("%q: let in", bad)
			}
		}
		if countAny(t, f, "SELECT count(*) FROM user_links") != 0 || forwardLinkUser(t, f, "Mum") != u {
			t.Fatal("malformed id was used")
		}
		f.a.ssoNow().forward.peers = nil
		if code, _ := forwardAs(t, f, "Mum", mumID); code == 200 || countAny(t, f, "SELECT count(*) FROM user_links") != 0 {
			t.Fatal("untrusted peer's id was used")
		}
	})
}

// jellyfinPageSignIn makes the person "mum" with the Jellyfin page, so they
// have a Jellyfin link and no proxy link.
func jellyfinPageSignIn(t *testing.T, f *fixture, rawID string) {
	t.Helper()
	own := ownerOf(t, f)
	ms := idMediaServer(t, rawID)
	own.do(t, f, "PUT", "/api/v1/auth/settings", `{"jellyfin":{"on":true,"url":"`+ms.URL+`","join":"everyone"},"confirm_everyone":true}`)
	resp, out := call(t, client(t), "POST", f.srv.URL+"/api/v1/auth/media-server/jellyfin", `{"name":"mum","password":"right"}`, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("jellyfin sign-in: %d %s", resp.StatusCode, out)
	}
}

func TestForwardAuthMediaIDSafety(t *testing.T) {
	users := func(f *fixture) int { return countAny(t, f, "SELECT count(*) FROM users") }
	events := func(f *fixture, action string) int {
		var n int
		if err := f.s.ReadEvents().QueryRow("SELECT count(*) FROM events WHERE kind = ? AND json_extract(data, '$.action') = ?", EventAccountChanged, action).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("join off: someone else's id takes nothing over", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		// Joining off, so the proxy sign-ins are known names only.
		f.a.ssoNow().forward.opt.AllowJoin = false
		own := ownerOf(t, f)
		_ = own
		// Mum is a person with a proxy link and a Jellyfin link.
		f.a.ssoNow().forward.opt.AllowJoin = true
		forwardAs(t, f, "Mum", mumID)
		mum := forwardLinkUser(t, f, "Mum")
		f.a.ssoNow().forward.opt.AllowJoin = false
		before := users(f)
		if code, _ := forwardAs(t, f, "Mallory", mumID); code != 403 {
			t.Fatalf("stranger with Mum's id: %d, want 403", code)
		}
		if forwardLinkUser(t, f, "Mallory") != 0 || forwardLinkUser(t, f, "Mum") != mum || jellyfinLinkUser(t, f, mumID) != mum || users(f) != before {
			t.Fatal("Mum's links or the user list changed")
		}
		if code, _ := forwardAs(t, f, "Mum", mumID); code != 200 {
			t.Fatalf("Mum can no longer sign in: %d", code)
		}
	})

	t.Run("a known name with a different Jellyfin id: refused", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		ownerOf(t, f)
		// Mum signs in with her id; later another Jellyfin user carries the
		// name "Mum" (a rename freed it) and comes through the proxy.
		forwardAs(t, f, "Mum", mumID)
		mum := forwardLinkUser(t, f, "Mum")
		if code, _ := forwardAs(t, f, "Mum", dadID); code != 403 {
			t.Fatalf("name Mum with another id: %d, want 403", code)
		}
		if jellyfinLinkUser(t, f, mumID) != mum || jellyfinLinkUser(t, f, dadID) != 0 {
			t.Fatal("links changed")
		}
		if code, _ := forwardAs(t, f, "Mum", mumID); code != 200 {
			t.Fatalf("Mum can no longer sign in: %d", code)
		}
	})

	t.Run("target already has a proxy link: refused, nothing moved", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		ownerOf(t, f)
		forwardAs(t, f, "Mum", mumID)
		mum := forwardLinkUser(t, f, "Mum")
		before := users(f)
		if code, _ := forwardAs(t, f, "Mallory", mumID); code != 403 {
			t.Fatalf("join on, id of a person with a proxy link: %d, want 403", code)
		}
		if forwardLinkUser(t, f, "Mum") != mum || forwardLinkUser(t, f, "Mallory") != 0 || users(f) != before {
			t.Fatal("proxy link moved or account made")
		}
	})

	t.Run("target with no proxy link and join on: attached and recorded", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		jellyfinPageSignIn(t, f, mumID)
		mum := jellyfinLinkUser(t, f, mumID)
		before := users(f)
		if code, body := forwardAs(t, f, "Mum", mumID); code != 200 {
			t.Fatalf("attach: %d %s", code, body)
		}
		if forwardLinkUser(t, f, "Mum") != mum || users(f) != before || events(f, "sign_in_linked") != 1 {
			t.Fatalf("not attached or not recorded: proxy user %d want %d, events %d", forwardLinkUser(t, f, "Mum"), mum, events(f, "sign_in_linked"))
		}
	})

	t.Run("target with no proxy link and join off: refused", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		f.a.ssoNow().forward.opt.AllowJoin = false
		jellyfinPageSignIn(t, f, mumID)
		if code, _ := forwardAs(t, f, "Mum", mumID); code != 403 || forwardLinkUser(t, f, "Mum") != 0 {
			t.Fatal("attached with joining off")
		}
	})

	t.Run("capitals and dashes match the stored id", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		jellyfinPageSignIn(t, f, mumID)
		mum := jellyfinLinkUser(t, f, mumID)
		dashed := strings.ToUpper(mumID[:8] + "-" + mumID[8:12] + "-" + mumID[12:16] + "-" + mumID[16:20] + "-" + mumID[20:])
		before := users(f)
		if code, _ := forwardAs(t, f, "Mum", dashed); code != 200 || forwardLinkUser(t, f, "Mum") != mum || users(f) != before {
			t.Fatal("dashed uppercase id did not match the stored one")
		}
	})

	t.Run("Jellyfin page stores the id in the same form", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		jellyfinPageSignIn(t, f, strings.ToUpper(mumID))
		if jellyfinLinkUser(t, f, mumID) == 0 {
			t.Fatal("uppercase id from the server was not stored in lowercase")
		}
	})

	t.Run("a new person is stored with the lowercase id", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		ownerOf(t, f)
		forwardAs(t, f, "Dad", strings.ToUpper(dadID))
		if jellyfinLinkUser(t, f, dadID) == 0 || jellyfinLinkUser(t, f, strings.ToUpper(dadID)) != 0 {
			t.Fatal("id not normalised")
		}
	})

	t.Run("junk id: refused, nothing made", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		ownerOf(t, f)
		for _, bad := range []string{"junk", "abc123", strings.Repeat("z", 32)} {
			if code, _ := forwardAs(t, f, "Mum", bad); code != 403 {
				t.Fatalf("%q: %d, want 403", bad, code)
			}
		}
		if countAny(t, f, "SELECT count(*) FROM user_links") != 0 || countAny(t, f, "SELECT count(*) FROM sso_links") != 0 {
			t.Fatal("junk id made a link")
		}
	})

	t.Run("id stored in another form by an older version still fits", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		ownerOf(t, f)
		forwardAs(t, f, "Mum", mumID)
		dashed := strings.ToUpper(mumID[:8] + "-" + mumID[8:12] + "-" + mumID[12:16] + "-" + mumID[16:20] + "-" + mumID[20:])
		if err := f.s.WriteCore(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE user_links SET external_id = ? WHERE external_id = ?", dashed, mumID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if code, _ := forwardAs(t, f, "Mum", mumID); code != 200 {
			t.Fatalf("Mum locked out by an old-form id: %d", code)
		}
	})

	t.Run("imported member still waiting: proxy name gets its own account as without the header", func(t *testing.T) {
		f := gated(t, forwardMediaOptions(mediaIDHeader))
		ownerOf(t, f)
		waiting := imported(t, f, "Mum", webserver.RoleMember, ProviderJellyfin, mumID, "Mum", webserver.PermAsk)
		if code, body := forwardAs(t, f, "Mum", mumID); code != 200 {
			t.Fatalf("sign-in refused: %d %s", code, body)
		}
		if state, _, _, _ := stateOf(t, f, waiting); state != "disabled" {
			t.Fatalf("waiting member state %q: the proxy must not turn them on", state)
		}
		if u := forwardLinkUser(t, f, "Mum"); u == 0 || u == waiting || jellyfinLinkUser(t, f, mumID) != waiting {
			t.Fatal("proxy name took over the waiting member")
		}
	})
}

func TestForwardAuthMediaIDHeaderName(t *testing.T) {
	for _, h := range []string{"Bad Header", "x:y", "a\nb"} {
		if _, err := newForwardRuntime(ForwardAuthOptions{Issuer: "https://proxy.example.test", TrustedPeers: []string{"127.0.0.1"}, MediaIDHeader: h}); err == nil {
			t.Fatalf("header name %q accepted", h)
		}
	}
}
