package accounts

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// A plugin's media server: the owner links people on it for their watch
// history, and the link is never a way to sign in nor counted as one.
func TestPluginServerLink(t *testing.T) {
	f := gated(t, Options{})
	f.a.SetMediaLinks(MediaLinks{
		Servers: func(context.Context) ([]LinkServer, error) {
			return []LinkServer{{ID: 8, Name: "Tofa", Kind: "plugin:tofa", URL: "plugin://tofa"}}, nil
		},
		Accounts: func(context.Context, int64) ([]ServerAccount, error) {
			return []ServerAccount{{ID: "t1", Name: "Ana on Tofa"}}, nil
		},
	})
	own := ownerOf(t, f)
	ana := join(t, f, invite(t, f, own, `{"role":"member"}`), "ana")
	uid := userID(t, f, "ana")
	id := strconv.FormatInt(uid, 10)
	ctx := context.Background()

	// People cannot link themselves there, nor see it offered.
	if _, out := ana.do(t, f, "GET", "/api/v1/auth/media-link", ""); strings.Contains(out, "Tofa") {
		t.Fatalf("offered to a member: %s", out)
	}
	if resp, _ := ana.do(t, f, "POST", "/api/v1/auth/media-link/8", `{"name":"ana","password":"x"}`); resp.StatusCode != 404 {
		t.Fatalf("self link: %d", resp.StatusCode)
	}
	if resp, out := own.do(t, f, "PUT", "/api/v1/users/"+id+"/media-link", `{"server":8,"account":"t1"}`); resp.StatusCode != 200 || !strings.Contains(out, `"provider":"plugin:tofa"`) {
		t.Fatalf("owner link: %d %s", resp.StatusCode, out)
	}
	// Its words name the server, not the stored kind.
	join(t, f, invite(t, f, own, `{"role":"member"}`), "bo")
	boID := strconv.FormatInt(userID(t, f, "bo"), 10)
	if resp, out := own.do(t, f, "PUT", "/api/v1/users/"+boID+"/media-link", `{"server":8,"account":"t1"}`); resp.StatusCode != 409 || !strings.Contains(out, "this Tofa account") {
		t.Fatalf("taken: %d %s", resp.StatusCode, out)
	}
	links, _ := LinksOfPerson(ctx, f.s.Read(), uid)
	if len(links) != 1 || links[0].Provider != "plugin:tofa" || links[0].ExtID != "t1" {
		t.Fatalf("links = %v", links)
	}

	// Never a way in: not a sign-in kind, not counted, and a person with no
	// password and only a plugin link has no way in left.
	if resp, _ := call(t, &http.Client{}, "POST", f.srv.URL+"/api/v1/auth/media-server/plugin:tofa", `{"name":"t1","password":"x"}`, nil); resp.StatusCode == 200 {
		t.Fatal("signed in through a plugin link")
	}
	err := f.s.WriteCore(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE users SET password_hash = '' WHERE id = ?", uid)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, count := range map[string]func() (int, error){
		"besides a jellyfin link": func() (int, error) { return waysInBesidesLink(ctx, f.s.Read(), uid, "jellyfin") },
		"besides plex":            func() (int, error) { return otherWaysIn(ctx, f.s.Read(), uid) },
		"besides a single sign-on": func() (int, error) {
			return waysInBesidesSSO(ctx, f.s.Read(), uid, "oidc", "https://id.example")
		},
	} {
		if n, err := count(); err != nil || n != 0 {
			t.Errorf("%s: %d ways in, %v", name, n, err)
		}
	}
	if w, err := waitsForSignIn(ctx, f.s.Read(), uid); err != nil || w {
		t.Errorf("a plugin link let an imported person wait for a sign-in: %v %v", w, err)
	}

	// Only the owner removes it: the person cannot drop it themselves.
	if resp, _ := ana.do(t, f, "DELETE", "/api/v1/auth/media-link/plugin:tofa", ""); resp.StatusCode == 204 {
		t.Fatal("a member removed an owner-made plugin link")
	}

	// Removing it never needs another way in, since it was never one.
	if resp, out := own.do(t, f, "DELETE", "/api/v1/users/"+id+"/media-link/plugin:tofa", ""); resp.StatusCode != 204 {
		t.Fatalf("owner unlink: %d %s", resp.StatusCode, out)
	}
	if links, _ := LinksOfPerson(ctx, f.s.Read(), uid); len(links) != 0 {
		t.Fatalf("links left: %v", links)
	}
}
