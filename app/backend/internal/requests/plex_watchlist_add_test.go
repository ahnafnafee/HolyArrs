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
)

// fakeDiscover is Plex's discover service for adding: a search, a watchlist
// per token and the add and remove actions.
type fakeDiscover struct {
	mu     sync.Mutex
	onList map[string]map[string]bool // token -> ratingKey -> on the watchlist
	puts   []string
	// bareSearch leaves ids out of search hits, so each needs its own page.
	bareSearch bool
	catalog    []map[string]any
}

func newFakeDiscover(t *testing.T, catalog ...map[string]any) (*fakeDiscover, *httptest.Server) {
	f := &fakeDiscover{onList: map[string]map[string]bool{}, catalog: catalog}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		tok := r.Header.Get("X-Plex-Token")
		if f.onList[tok] == nil {
			f.onList[tok] = map[string]bool{}
		}
		var out []map[string]any
		switch r.URL.Path {
		case "/library/search":
			// Real Plex: results sit in SearchResults[id=external].SearchResult[].Metadata,
			// and only when searchProviders=discover and includeMetadata=1 are sent.
			q := r.URL.Query()
			var hits []map[string]any
			if q.Get("searchProviders") == "discover" && q.Get("includeMetadata") == "1" {
				for _, m := range f.catalog {
					if f.bareSearch { // Plex often leaves the ids out of search hits
						c := map[string]any{}
						for k, v := range m {
							if k != "Guid" {
								c[k] = v
							}
						}
						m = c
					}
					hits = append(hits, map[string]any{"Metadata": m})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"MediaContainer": map[string]any{
				"SearchResults": []map[string]any{{"id": "external", "SearchResult": hits}}}})
			return
		case "/library/sections/watchlist/all":
			for _, m := range f.catalog {
				if f.onList[tok][m["ratingKey"].(string)] {
					out = append(out, m)
				}
			}
		case "/actions/addToWatchlist", "/actions/removeFromWatchlist":
			if r.Method != http.MethodPut {
				http.Error(w, "method", http.StatusMethodNotAllowed)
				return
			}
			f.puts = append(f.puts, r.URL.Path+" "+tok+" "+r.URL.Query().Get("ratingKey"))
			f.onList[tok][r.URL.Query().Get("ratingKey")] = r.URL.Path == "/actions/addToWatchlist"
		default:
			if k, ok := strings.CutPrefix(r.URL.Path, "/library/metadata/"); ok {
				for _, m := range f.catalog {
					if m["ratingKey"] == k {
						out = append(out, m)
					}
				}
				break
			}
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"MediaContainer": map[string]any{"Metadata": out}})
	}))
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeDiscover) putList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.puts...)
}

func addRig(t *testing.T) (*rig, *fakeDiscover, *Watchlists) {
	r, _, w := watchRig(t)
	f, srv := newFakeDiscover(t,
		plexMovie("k-other", "Dune", 1984, "tmdb://1"),
		plexMovie("k-dune", "Dune: Part Two", 2024, "tmdb://693134"),
		plexMovie("k-paper", "Paper Harbour", 2023, "tmdb://900002"))
	w.Base = srv.URL
	r.svc.WatchAdd = w.Push
	return r, f, w
}

func ownerAdd(t *testing.T, r *rig, on bool) {
	t.Helper()
	ctx := context.Background()
	set, _ := ReadSettings(ctx, r.st.Read())
	set.PlexWatchlistAdd = on
	if err := SaveSettings(ctx, r.st, set, domain.System); err != nil {
		t.Fatal(err)
	}
}

func personAdd(t *testing.T, r *rig, id int64, on bool) {
	t.Helper()
	if err := SaveWatchlistSwitches(context.Background(), r.st, id, WatchlistSwitches{Add: on}); err != nil {
		t.Fatal(err)
	}
}

func TestWatchlistAddNeedsBothSwitches(t *testing.T) {
	r, f, _ := addRig(t)
	ctx := context.Background()
	personAdd(t, r, r.ana.UserID, true) // the owner switch is off
	if _, err := r.svc.Ask(ctx, r.ana, "693134"); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	ownerAdd(t, r, true) // bo did not turn it on
	if _, err := r.svc.Ask(ctx, r.bo, "900002"); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	if got := f.putList(); len(got) != 0 {
		t.Fatalf("added without both switches: %v", got)
	}
}

func TestWatchlistAddThenTakeOffOnTurnDownAndWithdraw(t *testing.T) {
	r, f, _ := addRig(t)
	ctx := context.Background()
	ownerAdd(t, r, true)
	personAdd(t, r, r.ana.UserID, true)
	personAdd(t, r, r.bo.UserID, true)
	res, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	// The right title (matched by its TMDB id, not the 1984 Dune) goes on ana's list.
	if got := f.putList(); len(got) != 1 || got[0] != "/actions/addToWatchlist tok-ana k-dune" {
		t.Fatalf("puts %v", got)
	}
	// bo joins: added for bo too.
	if _, err := r.svc.Ask(ctx, r.bo, "693134"); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	if got := f.putList(); len(got) != 2 || got[1] != "/actions/addToWatchlist tok-bo k-dune" {
		t.Fatalf("puts after join %v", got)
	}
	// bo takes it back: only bo's copy goes.
	if err := r.svc.Withdraw(ctx, res.Ask.ID, r.bo, false); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	if got := f.putList(); len(got) != 3 || got[2] != "/actions/removeFromWatchlist tok-bo k-dune" {
		t.Fatalf("puts after withdraw %v", got)
	}
	// Turned down: ana's copy goes, and the keep-list is empty.
	if _, err := r.svc.TurnDown(ctx, res.Ask.ID, r.luis, ""); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	if got := f.putList(); len(got) != 4 || got[3] != "/actions/removeFromWatchlist tok-ana k-dune" {
		t.Fatalf("puts after turn down %v", got)
	}
	var n int
	_ = r.st.Read().QueryRow("SELECT count(*) FROM plex_watchlist_added").Scan(&n)
	if n != 0 {
		t.Fatalf("%d added rows left", n)
	}
}

func TestWatchlistAddNeverTouchesWhatThePersonAddedByHand(t *testing.T) {
	r, f, _ := addRig(t)
	ctx := context.Background()
	ownerAdd(t, r, true)
	personAdd(t, r, r.ana.UserID, true)
	f.mu.Lock()
	f.onList["tok-ana"] = map[string]bool{"k-paper": true} // ana put it there herself
	f.mu.Unlock()
	res, err := r.svc.Ask(ctx, r.ana, "900002")
	if err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	if _, err := r.svc.TurnDown(ctx, res.Ask.ID, r.luis, ""); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	if got := f.putList(); len(got) != 0 {
		t.Fatalf("touched a title the person added: %v", got)
	}
}

func TestWatchlistAddRemovedRequestTakesOffForEveryone(t *testing.T) {
	r, f, _ := addRig(t)
	ctx := context.Background()
	ownerAdd(t, r, true)
	personAdd(t, r, r.ana.UserID, true)
	personAdd(t, r, r.bo.UserID, true)
	res, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Ask(ctx, r.bo, "693134"); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	// The owner removes the whole request: both lists lose it.
	if err := r.svc.Remove(ctx, res.Ask.ID, r.luis); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	got := f.putList()
	if len(got) != 4 {
		t.Fatalf("puts %v", got)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.onList["tok-ana"]["k-dune"] || f.onList["tok-bo"]["k-dune"] {
		t.Fatalf("still on a list: %v", f.onList)
	}
}

// A show whose search hit carries no ids: HolyArrs reads its own page and
// matches on the TVDB id; a same-named movie is never picked.
func TestWatchlistAddShowWithoutIdsInSearch(t *testing.T) {
	r, f, _ := addRig(t)
	show := plexMovie("k-show", "Lab Show", 2025, "tvdb://200")
	show["type"] = "show"
	f.mu.Lock()
	f.catalog = append([]map[string]any{plexMovie("k-decoy", "Lab Show", 2025, "tmdb://100"), show}, f.catalog...)
	f.bareSearch = true
	f.mu.Unlock()
	ctx := context.Background()
	ownerAdd(t, r, true)
	personAdd(t, r, r.ana.UserID, true)
	if _, err := r.svc.AskShow(ctx, r.ana, "tvdb:200", []int{1}); err != nil {
		t.Fatal(err)
	}
	r.svc.sending.Wait()
	if got := f.putList(); len(got) != 1 || got[0] != "/actions/addToWatchlist tok-ana k-show" {
		t.Fatalf("puts %v", got)
	}
}
