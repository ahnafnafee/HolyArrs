package mediaservers

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// ownedPlex is a Plex server with a movie library (1), a TV library (2) and
// a second movie library (3) that is never counted as owned. gone drops the
// movie from library 1.
func ownedPlex(t *testing.T, gone *atomic.Bool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/library/sections":
			_, _ = rw.Write([]byte(`<MediaContainer><Directory key="1" type="movie" title="Debrid films"/><Directory key="2" type="show" title="Debrid TV"/><Directory key="3" type="movie" title="Other"/></MediaContainer>`))
		case r.URL.Path == "/library/sections/1/all" && r.URL.Query().Get("type") == "1" && r.URL.Query().Get("includeGuids") == "1":
			if gone.Load() {
				_, _ = rw.Write([]byte(`<MediaContainer></MediaContainer>`))
				return
			}
			_, _ = rw.Write([]byte(`<MediaContainer><Video ratingKey="11" guid="plex://movie/x"><Guid id="tmdb://329865"/><Guid id="imdb://tt2543164"/></Video></MediaContainer>`))
		case r.URL.Path == "/library/sections/2/all" && r.URL.Query().Get("type") == "2":
			// An old agent's guid still matches.
			_, _ = rw.Write([]byte(`<MediaContainer><Directory ratingKey="22" guid="com.plexapp.agents.thetvdb://81189?lang=en"><Guid id="tmdb://1396"/></Directory></MediaContainer>`))
		case r.URL.Path == "/library/sections/3/all":
			_, _ = rw.Write([]byte(`<MediaContainer><Video ratingKey="33"><Guid id="tmdb://603"/></Video></MediaContainer>`))
		default:
			rw.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// ownedJellyfin is the same libraries on Jellyfin (or Emby).
func ownedJellyfin(t *testing.T, gone *atomic.Bool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/Library/VirtualFolders":
			_, _ = rw.Write([]byte(`[{"Name":"Debrid films","CollectionType":"movies","ItemId":"1"},{"Name":"Debrid TV","CollectionType":"tvshows","ItemId":"2"},{"Name":"Other","CollectionType":"movies","ItemId":"3"}]`))
		case r.URL.Path == "/Items" && q.Get("ParentId") == "1" && q.Get("IncludeItemTypes") == "Movie":
			if gone.Load() {
				_, _ = rw.Write([]byte(`{"Items":[]}`))
				return
			}
			_, _ = rw.Write([]byte(`{"Items":[{"Id":"j11","ProviderIds":{"Tmdb":"329865","Imdb":"tt2543164"}}]}`))
		case r.URL.Path == "/Items" && q.Get("ParentId") == "2" && q.Get("IncludeItemTypes") == "Series":
			_, _ = rw.Write([]byte(`{"Items":[{"Id":"j22","ProviderIds":{"Tvdb":"81189","Tmdb":"1396"}}]}`))
		case r.URL.Path == "/Items" && q.Get("ParentId") == "3":
			_, _ = rw.Write([]byte(`{"Items":[{"Id":"j33","ProviderIds":{"Tmdb":"603"}}]}`))
		default:
			rw.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// route: PUT /api/v1/media-servers/{id}/owned
//
// Plex, Jellyfin and Emby count owned libraries the same way: the same
// switch, the same read and the same answers.
func TestOwnedLibrariesEveryKind(t *testing.T) {
	for _, kind := range []string{"plex", "jellyfin", "emby"} {
		t.Run(kind, func(t *testing.T) {
			var gone atomic.Bool
			srv := ownedPlex(t, &gone)
			if kind != "plex" {
				srv = ownedJellyfin(t, &gone)
			}
			testOwned(t, kind, srv.URL, &gone)
		})
	}
}

func testOwned(t *testing.T, kind, url string, gone *atomic.Bool) {
	ctx := context.Background()
	w := newWorld(t)
	m, err := Add(ctx, w.s, w.v, Input{Name: "Home", Kind: kind, URL: url, Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	// Paused keeps the background read from racing the one run below.
	l := &Linker{Store: w.s, Vault: w.v, Paused: true}
	mux := http.NewServeMux()
	(&Handlers{Store: w.s, Vault: w.v, Linker: l}).Routes(mux)
	base := "/api/v1/media-servers/" + strconv.FormatInt(m.ID, 10)
	do := func(method, path, body string) (int, string) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, base+path, strings.NewReader(body)))
		return rec.Code, rec.Body.String()
	}
	owned := func(k string, ids map[string]string) []string {
		t.Helper()
		on, err := OwnedOn(ctx, w.s.Read(), k, ids)
		if err != nil {
			t.Fatal(err)
		}
		return on
	}

	if code, out := do("PUT", "/owned", `{"keys":["1","2"," 1",""]}`); code != 200 || !strings.Contains(out, `"keys":["1","2"]`) || !strings.Contains(out, `"reading":true`) {
		t.Fatalf("pick: %d %s", code, out)
	}
	if err := l.ReadOwned(ctx); err != nil {
		t.Fatal(err)
	}
	if on := owned("movie", map[string]string{"tmdb": "329865"}); !slices.Equal(on, []string{"Home"}) {
		t.Fatalf("movie by tmdb: %v", on)
	}
	if on := owned("movie", map[string]string{"imdb": "tt2543164"}); len(on) != 1 {
		t.Fatalf("movie by imdb: %v", on)
	}
	if on := owned("show", map[string]string{"tvdb": "81189"}); len(on) != 1 {
		t.Fatalf("show by tvdb: %v", on)
	}
	// A movie id is not a show, and a library left off counts for nothing.
	if on := owned("show", map[string]string{"tmdb": "329865"}); len(on) != 0 {
		t.Fatalf("kind mix-up: %v", on)
	}
	if on := owned("movie", map[string]string{"tmdb": "603"}); len(on) != 0 {
		t.Fatalf("library off still owned: %v", on)
	}
	code, out := do("GET", "/libraries", "")
	if code != 200 || !strings.Contains(out, `"title":"Debrid films","kind":"movie","paths":[],"on":false,"owned":true`) ||
		strings.Contains(out, `"title":"Other","kind":"movie","paths":[],"on":false,"owned":true`) || !strings.Contains(out, `"owned":{"movies":1,"shows":1,"read_at":`) {
		t.Fatalf("libraries: %d %s", code, out)
	}

	// Gone from the server: no longer owned after the next read.
	gone.Store(true)
	if err := l.ReadOwned(ctx); err != nil {
		t.Fatal(err)
	}
	if on := owned("movie", map[string]string{"tmdb": "329865"}); len(on) != 0 {
		t.Fatalf("gone movie still owned: %v", on)
	}
	if on := owned("show", map[string]string{"tvdb": "81189"}); len(on) != 1 {
		t.Fatalf("show lost: %v", on)
	}

	// A switched-off server owns nothing.
	off := false
	if _, err := Change(ctx, w.s, w.v, m.ID, Input{Name: "Home", Kind: kind, URL: url, Enabled: &off}, domain.System); err != nil {
		t.Fatal(err)
	}
	if on := owned("show", map[string]string{"tvdb": "81189"}); len(on) != 0 {
		t.Fatalf("off server owns: %v", on)
	}
	on := true
	if _, err := Change(ctx, w.s, w.v, m.ID, Input{Name: "Home", Kind: kind, URL: url, Enabled: &on}, domain.System); err != nil {
		t.Fatal(err)
	}
	// No owned libraries left: the titles go at once, with no read.
	if code, out := do("PUT", "/owned", `{"keys":[]}`); code != 200 || !strings.Contains(out, `"reading":false`) {
		t.Fatalf("clear: %d %s", code, out)
	}
	if on := owned("show", map[string]string{"tvdb": "81189"}); len(on) != 0 {
		t.Fatalf("cleared server owns: %v", on)
	}
	if code, _ := do("PUT", "/owned", `nope`); code != 400 {
		t.Fatalf("bad body: %d", code)
	}
}

// A failed read keeps the last whole pass, and a server that only refreshes
// (Kodi, Subsonic) cannot count a library as owned.
func TestOwnedReadFailsKeepsLastPass(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	var gone atomic.Bool
	srv := ownedPlex(t, &gone)
	m, err := Add(ctx, w.s, w.v, Input{Name: "Home", Kind: "plex", URL: srv.URL, Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	l := &Linker{Store: w.s, Vault: w.v, Paused: true}
	if err := saveOwnedLibraries(ctx, w.s, m.ID, []string{"1"}, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := l.ReadOwned(ctx); err != nil {
		t.Fatal(err)
	}
	srv.Close()
	if err := l.ReadOwned(ctx); err == nil {
		t.Fatal("a server that is down read fine")
	}
	if on, _ := OwnedOn(ctx, w.s.Read(), "movie", map[string]string{"tmdb": "329865"}); len(on) != 1 {
		t.Fatalf("last pass lost: %v", on)
	}

	for _, k := range []string{"kodi", "subsonic"} {
		if ownsKind(k) {
			t.Fatalf("%s counts as owned", k)
		}
	}
}

// Many titles are looked up in one read: each gets its own servers, oldest
// first and once each, and a switched-off server never counts.
func TestOwnedOnEach(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	err := w.s.Write(ctx, func(tx *sql.Tx) error {
		for i, sv := range []struct {
			name string
			on   int
			refs [][2]string
		}{
			{"Plex", 1, [][2]string{{"movie", "tmdb:1"}, {"movie", "imdb:tt1"}, {"show", "tvdb:7"}}},
			{"Off", 0, [][2]string{{"movie", "tmdb:1"}}},
			{"Jelly", 1, [][2]string{{"movie", "tmdb:1"}, {"movie", "tmdb:2"}}},
		} {
			if _, err := tx.Exec(`INSERT INTO media_servers(id, created_at, created_by, updated_at, updated_by, name, kind, url, enabled) VALUES (?, 'a', '{}', 'a', '{}', ?, 'plex', 'http://x', ?)`, i+1, sv.name, sv.on); err != nil {
				return err
			}
			for _, ref := range sv.refs {
				if _, err := tx.Exec(`INSERT INTO media_server_owned(media_server_id, kind, ref, item, read_at) VALUES (?, ?, ?, 'x', 'a')`, i+1, ref[0], ref[1]); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ids := func(kv ...string) map[string]string { return map[string]string{kv[0]: kv[1]} }
	got, err := OwnedOnEach(ctx, w.s.Read(), []OwnedTitle{
		{"movie", map[string]string{"tmdb": "1", "imdb": "tt1"}}, {}, {"show", ids("tmdb", "1")}, {"movie", ids("tmdb", " 2 ")},
		{"show", ids("tvdb", "7")}, {"movie", ids("tmdb", "1")}, {"artist", ids("tmdb", "1")}, {"movie", nil},
	})
	want := [][]string{{"Plex", "Jelly"}, nil, nil, {"Jelly"}, {"Plex"}, {"Plex", "Jelly"}, nil, nil}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v %v, want %v", got, err, want)
	}
}
