package accounts

import (
	"context"
	"strconv"
	"strings"
	"testing"
)

// #2535: the picker gets Kodi apart, as the owner's, and a member never sees it.
func TestOwnerServersInPicker(t *testing.T) {
	f := gated(t, Options{})
	mediaLinked(t, f)
	m := f.a.media
	m.Owners = func(context.Context) ([]OwnerServer, error) {
		return []OwnerServer{{ID: 9, Name: "CoreELEC", Kind: "kodi", Account: "Master user"}, {ID: 10, Name: "Bedroom", Kind: "kodi", Error: "the kodi server did not answer"}}, nil
	}
	f.a.SetMediaLinks(m)
	own := ownerOf(t, f)
	ana := join(t, f, invite(t, f, own, `{"role":"member"}`), "ana")
	if resp, out := ana.do(t, f, "GET", "/api/v1/users/media-accounts", ""); resp.StatusCode != 403 || strings.Contains(out, "CoreELEC") {
		t.Fatalf("member: %d %s", resp.StatusCode, out)
	}
	resp, out := own.do(t, f, "GET", "/api/v1/users/media-accounts", "")
	if resp.StatusCode != 200 || !strings.Contains(out, `"owner_servers":[{"id":9,"name":"CoreELEC","kind":"kodi","account":"Master user"},{"id":10,"name":"Bedroom","kind":"kodi","account":"","error":"the kodi server did not answer"}]`) ||
		!strings.Contains(out, `"id":"kid1"`) {
		t.Fatalf("owner: %d %s", resp.StatusCode, out)
	}
	// Kodi is never linkable: its id is not a link server.
	if resp, _ := own.do(t, f, "PUT", "/api/v1/users/"+strconv.FormatInt(userID(t, f, "ana"), 10)+"/media-link", `{"server":9,"account":"kodi"}`); resp.StatusCode != 404 {
		t.Fatalf("link kodi: %d", resp.StatusCode)
	}
}

// Without Owners wired (older builds, tests) the list is empty, never null.
func TestOwnerServersUnset(t *testing.T) {
	f := gated(t, Options{})
	mediaLinked(t, f)
	own := ownerOf(t, f)
	if resp, out := own.do(t, f, "GET", "/api/v1/users/media-accounts", ""); resp.StatusCode != 200 || !strings.Contains(out, `"owner_servers":[]`) {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
}
