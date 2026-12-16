package requests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// fakeSimklLists plays Simkl for one signed-in person: activities, and the
// plantowatch movies list with one title.
type fakeSimklLists struct {
	mu    sync.Mutex
	stamp string
	reads []string // list reads, with their query
}

func (f *fakeSimklLists) serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/oauth2/device":
			_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "dev", "user_code": "SIMCODE", "verification_uri": "https://simkl.com/pin", "expires_in": 900, "interval": 1})
			return
		case "/oauth2/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "sim-ok", "refresh_token": "sim-ref", "expires_in": 7 * 86400})
			return
		}
		if r.Header.Get("simkl-api-key") != "sid" || r.Header.Get("Authorization") != "Bearer sim-ok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/sync/activities":
			_, _ = w.Write([]byte(`{"all":"` + f.stamp + `","movies":{"all":"` + f.stamp + `","plantowatch":"` + f.stamp + `"}}`))
		case "/sync/all-items/movies/plantowatch", "/sync/all-items/movies/completed":
			f.reads = append(f.reads, r.URL.Path+"?"+r.URL.RawQuery)
			_, _ = w.Write([]byte(`{"movies":[{"movie":{"title":"Quiet Orchard","ids":{"tmdb":"900003","imdb":"tt0000003"}}}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestSimklListWithSaversSignIn: a Simkl list is one status of the
// saver's Simkl list, read with their own sign-in. Simkl's activities come
// first: an unchanged list asks for nothing more, a changed one only for
// what changed since (date_from). A list saved by someone not signed in
// with Simkl reads nothing. My account's routes act only on the person
// signed in here, and only once the owner added a Simkl app.
func TestSimklListWithSaversSignIn(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	traktPeople(t, e)
	v, err := secrets.Open(ctx, e.s, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSimklLists{stamp: "2026-12-01T00:00:00Z"}
	auth := &metadata.SimklAuth{Secrets: v, Base: f.serve(t).URL}
	h := &OutsideListHandlers{Store: e.s, Queue: e.q, Secrets: v, SimklAuth: auth,
		Actor: func(r *http.Request) domain.Actor { return webserver.RequestActor(r) }}
	m := http.NewServeMux()
	h.SimklRoutes(m)
	asker := []webserver.Perm{webserver.PermAsk}
	ana := webserver.Caller{UserID: 2, Role: "member", Via: "session", Perms: asker}
	call := func(who webserver.Caller, method, path, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r = r.WithContext(webserver.ContextWith(r.Context(), who))
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if code, _ := call(ana, "POST", "/api/v1/my/simkl", ""); code != http.StatusConflict {
		t.Fatalf("sign-in before the Simkl app: %d", code)
	}
	if err := v.SetSetting(ctx, metadata.SimklKeyGroup, metadata.SimklKeyName, "sid", domain.System); err != nil {
		t.Fatal(err)
	}
	if code, body := call(ana, "POST", "/api/v1/my/simkl", `{"person_id":3}`); code != http.StatusOK || !strings.Contains(body, "SIMCODE") {
		t.Fatalf("Ana starts: %d %s", code, body)
	}
	if code, body := call(ana, "POST", "/api/v1/my/simkl/check", ""); code != http.StatusOK || !strings.Contains(body, `"state":"signed_in"`) || strings.Contains(body, "sim-ok") {
		t.Fatalf("Ana's check: %d %s", code, body)
	}
	if auth.SignedIn(ctx, 3) {
		t.Fatal("Ana's sign-in reached Bo")
	}
	kid := webserver.Caller{UserID: 2, Role: "member", Via: "session", Perms: asker, MaxRating: "PG"}
	if code, _ := call(kid, "POST", "/api/v1/my/simkl", ""); code != http.StatusForbidden {
		t.Fatalf("a Kid starts a Simkl sign-in: %d", code)
	}
	// No signed-in person on the request: nothing.
	if w := httptest.NewRecorder(); func() int { m.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/my/simkl", nil)); return w.Code }() != http.StatusForbidden {
		t.Fatalf("no person starts a Simkl sign-in: %d", w.Code)
	}

	if _, err := NormalListRef(ListSimkl, "favourites"); err == nil {
		t.Fatal("a status Simkl does not have was taken")
	}
	e.svc.SimklAuth = auth
	anas, err := AddOutsideList(ctx, e.s, OutsideListInput{Name: "Ana's", Kind: ListSimkl, Ref: "PlanToWatch"}, domain.Actor{Kind: "user", ID: 2})
	if err != nil || anas.Ref != "plantowatch" {
		t.Fatalf("add %+v %v", anas, err)
	}
	if res, err := e.svc.Sync(ctx, anas.ID, domain.System); err != nil || res.Added != 1 || len(f.reads) != 1 || f.reads[0] != "/sync/all-items/movies/plantowatch?extended=ids_only" {
		t.Fatalf("first read: %+v %v %q", res, err, f.reads)
	}
	before, _ := GetOutsideList(ctx, e.s.Read(), anas.ID)
	if _, err := e.svc.Sync(ctx, anas.ID, domain.System); err != nil || len(f.reads) != 1 {
		t.Fatalf("unchanged list read again: %v %q", err, f.reads)
	}
	// Nothing changed: the list keeps its last result, not an empty one.
	if after, _ := GetOutsideList(ctx, e.s.Read(), anas.ID); after.LastResult != before.LastResult || after.LastResult == "" {
		t.Fatalf("unchanged read shows %q, was %q", after.LastResult, before.LastResult)
	}
	f.stamp = "2026-12-05T00:00:00Z"
	if _, err := e.svc.Sync(ctx, anas.ID, domain.System); err != nil || len(f.reads) != 2 || !strings.Contains(f.reads[1], "date_from=2026-12-01") {
		t.Fatalf("changed list: %v %q", err, f.reads)
	}
	// Moved to another status, the list is read whole, not from the old
	// status's last read.
	if _, err := EditOutsideList(ctx, e.s, anas.ID, OutsideListInput{Name: "Ana's", Kind: ListSimkl, Ref: "completed"}, domain.Actor{Kind: "user", ID: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Sync(ctx, anas.ID, domain.System); err != nil || len(f.reads) != 3 || f.reads[2] != "/sync/all-items/movies/completed?extended=ids_only" {
		t.Fatalf("status changed: %v %q", err, f.reads)
	}
	bos, _ := AddOutsideList(ctx, e.s, OutsideListInput{Name: "Bo's", Kind: ListSimkl, Ref: "plantowatch"}, domain.Actor{Kind: "user", ID: 3})
	if _, err := e.svc.Sync(ctx, bos.ID, domain.System); err == nil || len(f.reads) != 3 {
		t.Fatalf("Bo's list read with Ana's sign-in: %v %q", err, f.reads)
	}
}
