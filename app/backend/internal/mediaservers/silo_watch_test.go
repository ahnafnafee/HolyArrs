package mediaservers

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// siloCatalogServer plays Silo's admin catalog and playback history: the
// movie list comes in two pages, and two accounts have finished plays.
func siloCatalogServer(t *testing.T, gone *atomic.Bool) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	page := func(next string, items ...string) string {
		p := `{"has_more":false}`
		if next != "" {
			p = `{"next_cursor":"` + next + `","has_more":true}`
		}
		return `{"items":[` + strings.Join(items, ",") + `],"page":` + p + `}`
	}
	play := func(user, name, item, typ, ended, season, episode string) string {
		return `{"user_id":"` + user + `","username":"` + name + `","media_item_id":"` + item + `","media_type":"` + typ + `","ended_at":"` + ended +
			`","completed":true,"season_number":` + season + `,"episode_number":` + episode + `}`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+tok || r.Method != http.MethodGet {
			rw.WriteHeader(http.StatusUnauthorized)
			return
		}
		q := r.URL.Query()
		if q.Get("limit") != "200" && r.URL.Path != "/api/v2/libraries" {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		seen = append(seen, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		switch {
		case r.URL.Path == "/api/v2/libraries":
			_, _ = rw.Write([]byte(`{"items":[{"id":"1","name":"Debrid films","type":"movies","paths":[],"enabled":true},` +
				`{"id":"2","name":"Debrid TV","type":"series","paths":[],"enabled":true},{"id":"3","name":"Other","type":"movies","paths":[],"enabled":true}]}`))
		case r.URL.Path == "/api/v2/admin/catalog/items" && q.Get("type") == "movie" && q.Get("library_id") == "1":
			if gone != nil && gone.Load() {
				_, _ = rw.Write([]byte(page("")))
				return
			}
			_, _ = rw.Write([]byte(page("", `{"content_id":"movie-tmdb-329865","type":"movie","tmdb_id":"329865","imdb_id":"tt2543164"}`)))
		case r.URL.Path == "/api/v2/admin/catalog/items" && q.Get("type") == "series" && q.Get("library_id") == "2":
			_, _ = rw.Write([]byte(page("", `{"content_id":"series-tvdb-81189","type":"series","tvdb_id":"81189","tmdb_id":"1396"}`)))
		case r.URL.Path == "/api/v2/admin/catalog/items" && q.Get("library_id") == "3":
			_, _ = rw.Write([]byte(page("", `{"content_id":"movie-tmdb-603","type":"movie","tmdb_id":"603"}`)))
		case r.URL.Path == "/api/v2/admin/catalog/items" && q.Get("type") == "movie" && q.Get("cursor") == "":
			_, _ = rw.Write([]byte(page("c2", `{"content_id":"movie-tmdb-1","type":"movie","tmdb_id":"1"}`)))
		case r.URL.Path == "/api/v2/admin/catalog/items" && q.Get("type") == "movie" && q.Get("cursor") == "c2":
			_, _ = rw.Write([]byte(page("", `{"content_id":"movie-tmdb-603","type":"movie","tmdb_id":"603","imdb_id":"tt0133093"}`,
				`{"content_id":"movie-tmdb-329865","type":"movie","tmdb_id":"329865"}`)))
		case r.URL.Path == "/api/v2/admin/catalog/items" && q.Get("type") == "series":
			_, _ = rw.Write([]byte(page("", `{"content_id":"series-s2","type":"series","tvdb_id":"200"}`, `{"content_id":"series-s1","type":"series","tvdb_id":"100"}`)))
		case r.URL.Path == "/api/v2/admin/catalog/items" && q.Get("type") == "episode":
			ids := q["content_ids"]
			slices.Sort(ids)
			if !slices.Equal(ids, []string{"e-1", "e-3", "e-9"}) {
				rw.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = rw.Write([]byte(page("", `{"content_id":"e-1","type":"episode","series_id":"series-s1"}`,
				`{"content_id":"e-3","type":"episode","series_id":"series-s1"}`, `{"content_id":"e-9","type":"episode","series_id":"series-zz"}`)))
		case r.URL.Path == "/api/v2/admin/playback-history":
			if q.Get("completed") != "true" {
				rw.WriteHeader(http.StatusBadRequest)
				return
			}
			if q.Get("series_id") == "series-s1" {
				_, _ = rw.Write([]byte(page("", play("1", "ana", "e-1", "episode", "2025-01-02T03:04:05.000Z", "1", "1"),
					play("2", "kid", "e-2", "episode", "2025-01-02T03:04:05.000Z", "1", "2"),
					play("3", "", "e-3", "episode", "2025-01-02T03:04:05.000Z", "1", "3"))))
				return
			}
			if q.Get("cursor") == "" {
				_, _ = rw.Write([]byte(page("p2", play("1", "ana", "movie-tmdb-603", "movie", "2025-01-03T03:04:05.000Z", "null", "null"),
					play("1", "ana", "movie-tmdb-603", "movie", "2025-01-02T03:04:05.000Z", "null", "null"),
					play("1", "ana", "e-1", "episode", "2025-01-02T03:04:05.000Z", "1", "1"))))
				return
			}
			_, _ = rw.Write([]byte(page("", play("2", "kid", "e-3", "episode", "2025-01-01T00:00:00.000Z", "1", "3"),
				play("2", "kid", "e-9", "episode", "2025-01-01T00:00:00.000Z", "1", "1"),
				play("3", "", "movie-tmdb-603", "movie", "2025-01-01T00:00:00.000Z", "null", "null"))))
		default:
			rw.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(seen) }
}

// Silo's finished plays are the watch history: a movie played twice counts
// twice, episodes find their show through the catalog, and plays of titles
// not in the Library, or by accounts deleted on Silo, are left out.
func TestSiloWatchHistory(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	watchTitles(t, w)
	srv, _ := siloCatalogServer(t, nil)
	if _, err := Add(ctx, w.s, w.v, Input{Name: "Silo", Kind: "silo", URL: srv.URL, Token: tok}, domain.System); err != nil {
		t.Fatal(err)
	}
	watchOn(t, w, true)
	if err := (&Linker{Store: w.s, Vault: w.v}).ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	want := []string{"1/ana/episode/1x1/1", "1/ana/movie/0x0/2", "2/kid/episode/1x3/1"}
	if got := watchRows(t, w); !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
}

// A show's season pack counts the episodes anyone on Silo finished, but not
// plays by an account deleted on Silo.
func TestSiloAdvancePacks(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	title, eps := packShow(t, w)
	srv, seen := siloCatalogServer(t, nil)
	if _, err := Add(ctx, w.s, w.v, Input{Name: "Silo", Kind: "silo", URL: srv.URL, Token: tok}, domain.System); err != nil {
		t.Fatal(err)
	}
	got := advanced{}
	if err := (&Linker{Store: w.s, Vault: w.v}).AdvancePacks(ctx, []int64{title}, got.fn); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(got[title], map[int64]bool{eps[0]: true, eps[1]: true}) {
		t.Fatalf("watched %v, episodes %v", got, eps)
	}
	if s := seen(); !slices.ContainsFunc(s, func(c string) bool { return strings.Contains(c, "series_id=series-s1") }) {
		t.Fatalf("calls %v", s)
	}
}

// A movie and a show open on Silo's item page at its browser address, or at
// its connection address when browsers can reach that.
func TestSiloWatchLinks(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	setTitleIDs(t, w, w.title, map[string]string{"tmdb": "329865"})
	show, _ := packShow(t, w)
	srv, _ := siloCatalogServer(t, nil)
	if _, err := Add(ctx, w.s, w.v, Input{Name: "Home", Kind: "silo", URL: srv.URL, Token: tok, WebURL: "https://silo.example.org/"}, domain.System); err != nil {
		t.Fatal(err)
	}
	l := &Linker{Store: w.s, Vault: w.v}
	for id, item := range map[int64]string{w.title: "movie-tmdb-329865", show: "series-s1"} {
		got, err := l.WatchLinks(ctx, id)
		want := "https://silo.example.org/item/" + item
		if err != nil || len(got) != 1 || got[0].URL != want || got[0].Kind != "silo" || got[0].Server != "Home" {
			t.Fatalf("title %d: %+v %v, want %s", id, got, err, want)
		}
	}
	if u := watchURL(domain.MediaServer{Kind: "silo", WebURL: "http://10.0.0.2:8090"}, "a b/c", ""); u != "http://10.0.0.2:8090/item/a%20b%2Fc" {
		t.Fatalf("escaped link %s", u)
	}
}

// Silo counts owned libraries like Plex, Jellyfin and Emby.
func TestOwnedLibrariesSilo(t *testing.T) {
	var gone atomic.Bool
	srv, _ := siloCatalogServer(t, &gone)
	testOwned(t, "silo", srv.URL, &gone)
}

// A server whose cursors go round in a circle stops with an error instead of
// being asked forever.
func TestSiloPagedCursorLoop(t *testing.T) {
	w := newWorld(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if calls.Add(1) > 10 {
			rw.WriteHeader(http.StatusTeapot)
			return
		}
		next := "a"
		if r.URL.Query().Get("cursor") == "a" {
			next = "b"
		}
		_, _ = rw.Write([]byte(`{"items":[],"page":{"next_cursor":"` + next + `","has_more":true}}`))
	}))
	t.Cleanup(srv.Close)
	l, m := addSilo(t, w, srv.URL, tok)
	err := l.siloPaged(context.Background(), m, "/api/v2/admin/catalog/items", url.Values{}, func(json.RawMessage) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "same pages") || calls.Load() != 3 {
		t.Fatalf("err %v after %d calls", err, calls.Load())
	}
}

// Episode lookups send at most siloIDsPerCall ids per call, so the URL stays
// short enough for a reverse proxy in front of Silo.
func TestSiloSeriesOfBatches(t *testing.T) {
	w := newWorld(t)
	var mu sync.Mutex
	var sizes []int
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		ids := r.URL.Query()["content_ids"]
		mu.Lock()
		sizes = append(sizes, len(ids))
		mu.Unlock()
		items := make([]string, len(ids))
		for i, id := range ids {
			items[i] = `{"content_id":"` + id + `","type":"episode","series_id":"s"}`
		}
		_, _ = rw.Write([]byte(`{"items":[` + strings.Join(items, ",") + `],"page":{"has_more":false}}`))
	}))
	t.Cleanup(srv.Close)
	l, m := addSilo(t, w, srv.URL, tok)
	var eps []string
	for i := range 250 {
		eps = append(eps, "episode-tvdb-"+strconv.Itoa(10000000+i))
	}
	got, err := l.siloSeriesOf(context.Background(), m, eps)
	if err != nil || len(got) != 250 || !slices.Equal(sizes, []int{100, 100, 50}) {
		t.Fatalf("got %d, err %v, calls %v", len(got), err, sizes)
	}
}
