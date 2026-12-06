package mediaservers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// siloUsersServer lists Silo's accounts on two pages, the way Silo pages
// its admin list, and checks the bearer key.
func siloUsersServer(t *testing.T, pages ...string) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+tok {
			rw.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/v2/admin/users" || r.URL.Query().Get("limit") != "200" {
			rw.WriteHeader(http.StatusNotFound)
			return
		}
		i := 0
		if r.URL.Query().Get("cursor") == "p2" {
			i = 1
		}
		_, _ = rw.Write([]byte(pages[i]))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// The people check reads every page of Silo's accounts and turns off only
// the person whose account is gone, never the owner.
func TestSiloRemovedPeople(t *testing.T) {
	w := newWorld(t)
	srv := siloUsersServer(t,
		`{"items":[{"id":"u1","username":"ana","enabled":true}],"page":{"next_cursor":"p2","has_more":true}}`,
		`{"items":[{"id":"u2","username":"kid","enabled":false}],"page":{"has_more":false}}`)
	peopleWorld(t, w, "silo")
	connected(t, w, "silo", srv.URL)
	l := &Linker{Store: w.s, Vault: w.v}
	if err := l.CheckRemovedPeople(context.Background()); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"boss": "active", "gone": "disabled", "ana": "active", "kid": "active"} {
		if got, _ := stateOf(t, w, name); got != want {
			t.Fatalf("%s is %s, want %s", name, got, want)
		}
	}
}

// Linking lists Silo's accounts by id and name.
func TestSiloServerAccounts(t *testing.T) {
	w := newWorld(t)
	srv := siloUsersServer(t,
		`{"items":[{"id":"u1","username":"ana","enabled":true},{"id":"u2","username":"kid","enabled":true}],"page":{"has_more":false}}`)
	connected(t, w, "silo", srv.URL)
	l := &Linker{Store: w.s, Vault: w.v}
	ls, err := l.LinkServers(context.Background())
	if err != nil || len(ls) != 1 || ls[0].Kind != "silo" {
		t.Fatalf("link servers %+v %v", ls, err)
	}
	as, err := l.ServerAccounts(context.Background(), ls[0].ID)
	if err != nil || len(as) != 2 || as[0].ID != "u1" || as[1].Name != "kid" {
		t.Fatalf("accounts %+v %v", as, err)
	}
}

// A list that is not Silo's, or empty, never turns anyone off.
func TestSiloRemovedPeopleBadList(t *testing.T) {
	for _, body := range []string{`{"items":[]}`, `[]`, `{"oops":1}`} {
		w := newWorld(t)
		srv := siloUsersServer(t, body)
		peopleWorld(t, w, "silo")
		connected(t, w, "silo", srv.URL)
		l := &Linker{Store: w.s, Vault: w.v}
		_ = l.CheckRemovedPeople(context.Background())
		if got, _ := stateOf(t, w, "gone"); got != "active" {
			t.Fatalf("%s: turned someone off", body)
		}
	}
}

// A server that keeps saying "more" while handing back the same two
// cursors and no people is given up on, not read forever.
func TestSiloAccountsCursorLoop(t *testing.T) {
	w := newWorld(t)
	srv := siloUsersServer(t,
		`{"items":[],"page":{"next_cursor":"p2","has_more":true}}`,
		`{"items":[],"page":{"next_cursor":"p1","has_more":true}}`)
	connected(t, w, "silo", srv.URL)
	l := &Linker{Store: w.s, Vault: w.v}
	ls, err := l.LinkServers(context.Background())
	if err != nil || len(ls) != 1 {
		t.Fatalf("link servers %+v %v", ls, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err = l.ServerAccounts(ctx, ls[0].ID)
	if err == nil || !strings.Contains(err.Error(), "too many") {
		t.Fatalf("loop not stopped by the page cap: %v", err)
	}
}
