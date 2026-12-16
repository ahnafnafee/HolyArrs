package requests

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// TestMyTraktOwnSignInOnly: My account's Trakt routes act only on
// the person signed in here: one person's sign-in, switch and sign-out
// never reach another's. Restricted accounts, Kids and plugins get nothing,
// and nothing works before the owner saved a Trakt client id.
func TestMyTraktOwnSignInOnly(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	traktPeople(t, e)
	v, err := secrets.Open(ctx, e.s, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	var good atomic.Bool
	good.Store(true)
	var auths []string
	srv := fakePrivateTrakt(t, &good, &auths)
	auth := &metadata.TraktAuth{Secrets: v, Base: srv.URL}
	h := &OutsideListHandlers{Store: e.s, Queue: e.q, Secrets: v, TraktAuth: auth,
		Actor: func(r *http.Request) domain.Actor { return webserver.RequestActor(r) }}
	m := http.NewServeMux()
	h.MyTraktRoutes(m)
	asker := []webserver.Perm{webserver.PermAsk}
	ana := webserver.Caller{UserID: 2, Role: "member", Via: "session", Perms: asker}
	bo := webserver.Caller{UserID: 3, Role: "member", Via: "session", Perms: asker}
	call := func(who webserver.Caller, method, path, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r = r.WithContext(webserver.ContextWith(r.Context(), who))
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	// No Trakt app yet: nothing starts.
	if code, body := call(ana, "POST", "/api/v1/my/trakt", ""); code != http.StatusConflict {
		t.Fatalf("sign-in before the Trakt app: %d %s", code, body)
	}
	if err := v.SetSetting(ctx, metadata.TraktKeyGroup, metadata.TraktKeyName, fakeTraktClient, domain.System); err != nil {
		t.Fatal(err)
	}
	// Ana signs in; the switch starts off. A person named in the body is
	// never used.
	if code, body := call(ana, "POST", "/api/v1/my/trakt", `{"person_id":3}`); code != http.StatusOK || !strings.Contains(body, "CODE") {
		t.Fatalf("Ana starts: %d %s", code, body)
	}
	if code, body := call(bo, "POST", "/api/v1/my/trakt/check", ""); code != http.StatusConflict {
		t.Fatalf("Bo finished Ana's sign-in: %d %s", code, body)
	}
	code, body := call(ana, "POST", "/api/v1/my/trakt/check", "")
	if code != http.StatusOK || !strings.Contains(body, `"state":"signed_in"`) || !strings.Contains(body, `"on":false`) || strings.Contains(body, "tok-ok") {
		t.Fatalf("Ana's check: %d %s", code, body)
	}
	if _, body := call(bo, "GET", "/api/v1/my/trakt", ""); !strings.Contains(body, `"signed_in":false`) || strings.Contains(body, "kim") {
		t.Fatalf("Bo sees Ana's sign-in: %s", body)
	}
	if code, body := call(ana, "PUT", "/api/v1/my/trakt", `{"on":true,"person_id":3}`); code != http.StatusOK || !strings.Contains(body, `"on":true`) {
		t.Fatalf("Ana turns it on: %d %s", code, body)
	}
	if st := auth.Status(ctx, 3); st.On {
		t.Fatal("Ana's switch reached Bo")
	}
	// A list Ana saved is read with her own sign-in; one Bo saved is not.
	e.svc.TraktBase, e.svc.TraktAuth = srv.URL, auth
	anas, _ := AddOutsideList(ctx, e.s, OutsideListInput{Name: "Ana's", Kind: ListTrakt, Ref: "kim/watchlist"}, domain.Actor{Kind: "user", ID: 2})
	if res, err := e.svc.Sync(ctx, anas.ID, domain.System); err != nil || res.Added != 1 || auths[len(auths)-1] != "Bearer tok-ok" {
		t.Fatalf("Ana's list with her sign-in: %+v %v %q", res, err, auths)
	}
	bos, _ := AddOutsideList(ctx, e.s, OutsideListInput{Name: "Bo's", Kind: ListTrakt, Ref: "kim/watchlist"}, domain.Actor{Kind: "user", ID: 3})
	if _, err := e.svc.Sync(ctx, bos.ID, domain.System); err == nil || auths[len(auths)-1] != "" {
		t.Fatalf("Bo's list read with Ana's sign-in: %v %q", err, auths)
	}
	// Bo signing out leaves Ana signed in.
	if code, _ := call(bo, "DELETE", "/api/v1/my/trakt", ""); code != http.StatusOK {
		t.Fatalf("Bo signs out: %d", code)
	}
	if !auth.SignedIn(ctx, 2) {
		t.Fatal("Bo's sign-out ended Ana's sign-in")
	}
	// Restricted accounts, Kids and plugins get nothing.
	for name, who := range map[string]webserver.Caller{
		"no ask": {UserID: 2, Role: "member", Via: "session"},
		"kid":    {UserID: 2, Role: "member", Via: "session", Perms: asker, MaxRating: "PG"},
		"plugin": {UserID: 2, Role: "member", Via: "plugin", Perms: asker, PluginID: "p"},
		"page":   {UserID: 2, Role: "member", Via: "session", Perms: asker, PluginID: "p", PageViewer: true},
	} {
		if _, body := call(who, "GET", "/api/v1/my/trakt", ""); !strings.Contains(body, `"allowed":false`) || strings.Contains(body, "kim") {
			t.Errorf("%s reads: %s", name, body)
		}
		for _, c := range [][3]string{{"POST", "/api/v1/my/trakt", ""}, {"POST", "/api/v1/my/trakt/check", ""}, {"PUT", "/api/v1/my/trakt", `{"on":false}`}, {"DELETE", "/api/v1/my/trakt", ""}} {
			if code, _ := call(who, c[0], c[1], c[2]); code != http.StatusForbidden {
				t.Errorf("%s %s %s: %d, want 403", name, c[0], c[1], code)
			}
		}
	}
	if !auth.SignedIn(ctx, 2) || !auth.Status(ctx, 2).On {
		t.Fatal("a refused call changed Ana's sign-in")
	}
	// No signed-in person on the request (or person 0): nothing either.
	for _, path := range []string{"/api/v1/my/trakt", "/api/v1/my/trakt/check"} {
		for name, r := range map[string]*http.Request{
			"none":     httptest.NewRequest("POST", path, nil),
			"person 0": httptest.NewRequest("POST", path, nil).WithContext(webserver.ContextWith(context.Background(), webserver.Caller{Role: "member", Via: "session", Perms: asker})),
		} {
			w := httptest.NewRecorder()
			m.ServeHTTP(w, r)
			if w.Code != http.StatusForbidden {
				t.Errorf("%s POST %s: %d, want 403", name, path, w.Code)
			}
		}
	}
}

// traktPeople adds the owner (1), Ana (2) and Bo (3): a Trakt sign-in
// belongs to a person here.
func traktPeople(t *testing.T, e *env) {
	t.Helper()
	if err := e.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT OR IGNORE INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES
			(1, 't', '{}', 't', '{}', 'luis', 'owner', 'x'), (2, 't', '{}', 't', '{}', 'ana', 'member', 'x'), (3, 't', '{}', 't', '{}', 'bo', 'member', 'x')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
