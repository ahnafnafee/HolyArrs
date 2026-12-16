package requests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// fakeWetrakr is WeTrakr's sign-in and tracking lists for one account.
type fakeWetrakr struct {
	mu       sync.Mutex
	approved bool
	revoked  bool
	refreshN int
	stamp    string
	lists    map[string][]wetrakrTitle // "planning/movies"
	writes   []string
	reads    int // watchlist page reads
	searches int // compact reads of a list
}

func wtTitle(id, tmdb int64, name, date string) wetrakrTitle {
	return wetrakrTitle{ID: id, Title: name, ReleaseDate: date, IDs: wetrakrIDs{TMDB: tmdb}}
}

func newFakeWetrakr(t *testing.T) (*fakeWetrakr, *httptest.Server) {
	f := &fakeWetrakr{lists: map[string][]wetrakrTitle{}, stamp: "2026-10-01T00:00:00Z"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		answer := func(status int, v any) {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(v)
		}
		if r.Header.Get("wetrakr-api-key") != "app-key" || r.Header.Get("wetrakr-api-version") != "1" ||
			!strings.HasPrefix(r.Header.Get("User-Agent"), "HolyArrs") {
			answer(401, map[string]any{"error": "INVALID_API_KEY"})
			return
		}
		switch r.URL.Path {
		case "/oauth/device/code":
			answer(200, map[string]any{"device_code": "dev", "user_code": "ABC123", "verification_url": "https://wetrakr.com/activate", "expires_in": 600, "interval": 5})
			return
		case "/oauth/device/token":
			if !f.approved {
				answer(400, map[string]any{"error": "authorization_pending"})
				return
			}
			answer(200, map[string]any{"access_token": "at-1", "refresh_token": "rt-1", "expires_in": 7 * 86400})
			return
		case "/oauth/token/refresh":
			if f.revoked {
				answer(401, map[string]any{"error": "TOKEN_REVOKED"})
				return
			}
			f.refreshN++
			answer(200, map[string]any{"access_token": "at-2", "refresh_token": "rt-2", "expires_in": 7 * 86400})
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer at-") || f.revoked {
			answer(401, map[string]any{"error": "TOKEN_REVOKED"})
			return
		}
		path := r.URL.Path
		switch {
		case path == "/account/settings":
			answer(200, map[string]any{"user": map[string]any{"username": "ana_wt"}})
		case path == "/oauth/logout":
			answer(200, map[string]any{"revoked": true})
		case path == "/sync/last_activities":
			answer(200, map[string]any{"movies": map[string]any{"last_tracking_planning_at": f.stamp}})
		case path == "/sync/tracking" || path == "/sync/tracking/remove":
			var body map[string][]wetrakrItem
			_ = json.NewDecoder(r.Body).Decode(&body)
			added := 0
			for kind, items := range body {
				for _, it := range items {
					f.writes = append(f.writes, path+" "+kind+" "+strconv.FormatInt(it.IDs.TMDB, 10)+" "+it.Status)
					key := "planning/" + kind
					if path == "/sync/tracking" {
						f.lists[key] = append(f.lists[key], wetrakrTitle{ID: it.IDs.TMDB, IDs: it.IDs})
						added++
						continue
					}
					var keep []wetrakrTitle
					for _, x := range f.lists[key] {
						if !x.IDs.shares(it.IDs) {
							keep = append(keep, x)
						}
					}
					f.lists[key] = keep
				}
			}
			answer(200, map[string]any{"added": map[string]any{"total": added}})
		case strings.HasPrefix(path, "/sync/tracking/"):
			if r.URL.Query().Get("compact") == "" {
				f.reads++
			} else {
				f.searches++
			}
			got := f.lists[strings.TrimPrefix(path, "/sync/tracking/")]
			if got == nil {
				got = []wetrakrTitle{}
			}
			w.Header().Set("X-Pagination-Page-Count", "1")
			answer(200, got)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeWetrakr) do(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

func (f *fakeWetrakr) written() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.writes...)
}

// wtRig is the show rig with the app key saved and ana signed in.
func wtRig(t *testing.T) (*rig, *fakeWetrakr, *Wetrakr) {
	t.Helper()
	r := showRig(t)
	ctx := context.Background()
	v, err := secrets.Open(ctx, r.st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	f, srv := newFakeWetrakr(t)
	now := r.clock
	w := &Wetrakr{Asks: r.svc, Vault: v, Base: srv.URL, Now: func() time.Time { return now }}
	r.svc.WatchAdd = w.Push
	if err := r.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE users SET perms = '["ask"]' WHERE role = 'member'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	key := "app-key"
	if err := w.SetApp(ctx, &key, nil, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := w.StartSignIn(ctx, r.ana.UserID, domain.System); err != nil {
		t.Fatal(err)
	}
	if st, err := w.CheckSignIn(ctx, r.ana.UserID); err != nil || st != WetrakrWaiting {
		t.Fatalf("before approval: %q %v", st, err)
	}
	f.do(func() { f.approved = true })
	now = now.Add(10 * time.Second)
	if st, err := w.CheckSignIn(ctx, r.ana.UserID); err != nil || st != WetrakrSignedIn {
		t.Fatalf("after approval: %q %v", st, err)
	}
	return r, f, w
}

func wtSwitch(t *testing.T, r *rig, id int64, movies, shows, add bool) {
	t.Helper()
	if err := wtExec(context.Background(), r.st, wtSwitchesSQL, id, movies, shows, add); err != nil {
		t.Fatal(err)
	}
}

func TestWetrakrImportAsksOnceAndReadsOnlyWhenChanged(t *testing.T) {
	r, f, w := wtRig(t)
	ctx := context.Background()
	p, err := readWetrakrPerson(ctx, r.st.Read(), r.ana.UserID)
	if err != nil || p.username != "ana_wt" || p.secret == 0 {
		t.Fatalf("signed in %+v %v", p, err)
	}
	if need, _, _ := w.Probe(ctx, r.clock); need {
		t.Fatal("probe wants a pass with every switch off")
	}
	wtSwitch(t, r, r.ana.UserID, true, false, false)
	if need, _, _ := w.Probe(ctx, r.clock); !need {
		t.Fatal("probe skips a person with a switch on")
	}
	f.do(func() {
		f.lists["planning/movies"] = []wetrakrTitle{wtTitle(1, 693134, "Dune: Part Two", "2024-03-01"), {ID: 2, Title: "No ids"}}
	})
	res, err := w.Pass(ctx, r.ana.UserID)
	if err != nil || res.Asked != 1 || res.Read != 2 {
		t.Fatalf("pass %+v %v", res, err)
	}
	items, err := readWetrakrItems(ctx, r.st.Read(), r.ana.UserID)
	if err != nil || len(items) != 2 {
		t.Fatalf("items %+v %v", items, err)
	}
	states := map[string]string{}
	for _, it := range items {
		states[it.Name] = it.State
	}
	if states["Dune: Part Two"] != WatchAsked || states["No ids"] != WatchNoMatch {
		t.Fatalf("states %v", states)
	}
	// Unchanged watchlist: not read again.
	if res, err := w.Pass(ctx, r.ana.UserID); err != nil || res.Read != 0 || f.reads != 1 {
		t.Fatalf("second pass %+v %v, %d reads", res, err, f.reads)
	}
	// Changed: read again, only the new one is asked.
	f.do(func() {
		f.stamp = "2026-10-02T00:00:00Z"
		f.lists["planning/movies"] = append(f.lists["planning/movies"], wtTitle(3, 900003, "Quiet Orchard", "2022-01-01"))
	})
	if res, err := w.Pass(ctx, r.ana.UserID); err != nil || res.Asked != 1 {
		t.Fatalf("third pass %+v %v", res, err)
	}
}

func TestWetrakrAddsRequestsAndTakesOffOnlyItsOwn(t *testing.T) {
	r, f, w := wtRig(t)
	ctx := context.Background()
	wtSwitch(t, r, r.ana.UserID, false, false, true)
	// Already watched on WeTrakr: adding would move it out of watched.
	f.do(func() { f.lists["watched/movies"] = []wetrakrTitle{wtTitle(9, 900002, "Paper Harbour", "2023-01-01")} })
	if _, err := r.svc.Ask(ctx, r.ana, "900002"); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	if got := f.written(); len(got) != 0 {
		t.Fatalf("moved a watched title: %v", got)
	}
	res, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	if got := f.written(); len(got) != 1 || got[0] != "/sync/tracking movies 693134 planning" {
		t.Fatalf("writes %v", got)
	}
	w.Push(ctx, true, res.Ask.ID, []int64{r.ana.UserID}) // twice: once only
	if _, err := r.svc.TurnDown(ctx, res.Ask.ID, r.luis, ""); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	if got := f.written(); len(got) != 2 || got[1] != "/sync/tracking/remove movies 693134 planning" {
		t.Fatalf("writes after turn down %v", got)
	}
	var n int
	_ = r.st.Read().QueryRow("SELECT count(*) FROM wetrakr_added").Scan(&n)
	if n != 0 {
		t.Fatalf("%d added rows left", n)
	}
}

func TestWetrakrRefreshesAndEndsARevokedSignIn(t *testing.T) {
	r, f, w := wtRig(t)
	ctx := context.Background()
	wtSwitch(t, r, r.ana.UserID, true, true, false)
	base := w.Now()
	w.Now = func() time.Time { return base.Add(8 * 24 * time.Hour) }
	if tok, err := w.access(ctx, r.ana.UserID); err != nil || tok != "at-2" || f.refreshN != 1 {
		t.Fatalf("refresh %q %v", tok, err)
	}
	f.do(func() { f.revoked = true })
	if _, err := w.Pass(ctx, r.ana.UserID); !errors.Is(err, ErrWetrakrSignedOut) {
		t.Fatalf("pass after revoke: %v", err)
	}
	p, err := readWetrakrPerson(ctx, r.st.Read(), r.ana.UserID)
	if err != nil || p.secret != 0 || p.problem == "" {
		t.Fatalf("sign-in kept %+v %v", p, err)
	}
	var n int
	_ = r.st.Read().QueryRow("SELECT count(*) FROM secrets WHERE kind = 'wetrakr_tokens'").Scan(&n)
	if n != 0 {
		t.Fatalf("%d token secrets left", n)
	}
}

func TestWetrakrSignOutForgets(t *testing.T) {
	r, _, w := wtRig(t)
	ctx := context.Background()
	if err := w.SignOut(ctx, r.ana.UserID); err != nil {
		t.Fatal(err)
	}
	if tok, err := w.access(ctx, r.ana.UserID); err != nil || tok != "" {
		t.Fatalf("after sign-out %q %v", tok, err)
	}
}

func TestWetrakrLeavesWhatItDidNotPutThere(t *testing.T) {
	r, f, w := wtRig(t)
	ctx := context.Background()
	wtSwitch(t, r, r.ana.UserID, true, false, true)
	// A title read from the watchlist is already there: nothing is written,
	// and no list is searched for it.
	f.do(func() {
		f.lists["planning/movies"] = []wetrakrTitle{wtTitle(1, 693134, "Dune: Part Two", "2024-03-01")}
	})
	if res, err := w.Pass(ctx, r.ana.UserID); err != nil || res.Asked != 1 {
		t.Fatalf("pass %+v %v", res, err)
	}
	r.svc.sending.Wait()
	if got := f.written(); len(got) != 0 || f.searches != 0 {
		t.Fatalf("writes %v, %d searches", got, f.searches)
	}
	// A title the person has since moved to another list stays there.
	res, err := r.svc.Ask(ctx, r.ana, "900002")
	if err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	f.do(func() {
		f.lists["watched/movies"], f.lists["planning/movies"] = []wetrakrTitle{wtTitle(9, 900002, "Paper Harbour", "2023-01-01")}, nil
	})
	if _, err := r.svc.TurnDown(ctx, res.Ask.ID, r.luis, ""); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	if got := f.written(); len(got) != 1 {
		t.Fatalf("writes %v", got)
	}
}
