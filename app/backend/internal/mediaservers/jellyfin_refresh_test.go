package mediaservers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// fakeJellyfin lists its libraries and their titles, like Jellyfin 10.9 to
// 12.x, and records every call. items answers /Items per library id.
func fakeJellyfin(t *testing.T, items map[string]string) (*httptest.Server, func() []call) {
	var mu sync.Mutex
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		calls = append(calls, call{r.Method, r.URL.Path, r.URL.RawQuery, "", string(b)})
		mu.Unlock()
		if !strings.Contains(r.Header.Get("Authorization"), `Token="`+tok+`"`) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/Items/gone/Refresh":
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/Library/Media/Updated", r.URL.Path == "/Library/Refresh", strings.HasSuffix(r.URL.Path, "/Refresh"):
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/Library/VirtualFolders":
			_, _ = io.WriteString(w, `[{"Name":"Shows","CollectionType":"tvshows","ItemId":"lib-tv","Locations":["/media/tvshows","/media/uk-shows/","/media/shared-tv"]},`+
				`{"Name":"Movies","CollectionType":"movies","ItemId":"lib-mv","Locations":["/media/movies","/media/shared"]},`+
				`{"Name":"Music","CollectionType":"music","ItemId":"lib-mu","Locations":["/media/music"]},`+
				`{"Name":"Family","CollectionType":"movies","ItemId":"lib-fam","Locations":["/media/shared"]},`+
				`{"Name":"Everything","CollectionType":"","ItemId":"lib-mix","Locations":["/media/shared-tv"]},`+
				`{"Name":"Home","CollectionType":"homevideos","ItemId":"lib-home","Locations":["/media/home"]},`+
				`{"Name":"Collections","CollectionType":"boxsets","ItemId":"lib-box","Locations":["/config/collections"]}]`)
		case r.URL.Path == "/Items":
			body, ok := items[r.URL.Query().Get("ParentId")]
			if !ok {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = io.WriteString(w, body)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []call { mu.Lock(); defer mu.Unlock(); return append([]call{}, calls...) }
}

// refreshed lists the item ids refreshed, and "all" for a full refresh.
func refreshed(t *testing.T, cs []call) []string {
	t.Helper()
	var out []string
	for _, c := range cs {
		switch {
		case c.method == http.MethodPost && c.path == "/Library/Refresh":
			out = append(out, "all")
		case c.method == http.MethodPost && strings.HasPrefix(c.path, "/Items/") && strings.HasSuffix(c.path, "/Refresh"):
			q, _ := url.ParseQuery(c.query)
			if q.Get("Recursive") != "true" || q.Get("MetadataRefreshMode") != "Default" || q.Get("ReplaceAllMetadata") != "false" || q.Get("ReplaceAllImages") != "false" {
				t.Fatalf("item refresh query %q", c.query)
			}
			out = append(out, strings.TrimSuffix(strings.TrimPrefix(c.path, "/Items/"), "/Refresh"))
		}
	}
	return out
}

func jellyfinServer(t *testing.T, srvURL string) (domain.MediaServer, *Linker) {
	t.Helper()
	w := newWorld(t)
	m, err := Add(context.Background(), w.s, w.v, Input{Name: "Jellyfin", Kind: "jellyfin", URL: srvURL, Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return m, &Linker{Store: w.s, Vault: w.v, Delay: time.Hour}
}

// A new episode refreshes its show and a new track its album; a movie
// refreshes only the library that holds it, never every library. Each once
// per batch, with no path report.
func TestJellyfinRefreshesTheTitle(t *testing.T) {
	srv, calls := fakeJellyfin(t, map[string]string{
		"lib-tv": `{"Items":[{"Id":"sh-1","Path":"/media/tvshows/Pointless"},{"Id":"sh-2","Path":"/media/uk-shows/Grand Day Out"},{"Id":"sh-3","Path":"/media/tvshows/Point"}]}`,
		"lib-mv": `{"Items":[{"Id":"mv-1","Path":"/media/movies/Arrival (2016)/Arrival (2016).mkv"},{"Id":"mv-2","Path":"/media/movies/Heat (1995)/Heat.mkv"}]}`,
		"lib-mu": `{"Items":[{"Id":"ar-1","Path":"/media/music/Some Artist"}]}`,
		"ar-1":   `{"Items":[{"Id":"al-1","Path":"/media/music/Some Artist/Old Album"}]}`,
	})
	m, l := jellyfinServer(t, srv.URL)
	err := l.Tell(context.Background(), m, []Update{
		{Path: "/media/tvshows/Pointless", Change: Created},
		{Path: "/media/uk-shows/Grand Day Out", Change: Created},
		{Path: "/media/movies/Arrival (2016)", Change: Modified},
		{Path: "/media/music/Some Artist/Old Album", Change: Created},
		{Path: "/media/tvshows/Pointless", Change: subtitleWritten},
	})
	if err != nil {
		t.Fatal(err)
	}
	cs := calls()
	for _, c := range cs {
		if c.path == "/Library/Media/Updated" {
			t.Fatal("Jellyfin got a path report")
		}
	}
	got := strings.Join(refreshed(t, cs), ",")
	if got != "sh-1,sh-2,lib-mv,al-1" {
		t.Fatalf("refreshed %s, want sh-1,sh-2,lib-mv,al-1", got)
	}
	// The TV and music libraries and the artist are each listed once.
	n := 0
	for _, c := range cs {
		if c.path == "/Items" {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("listed %d times, want 3", n)
	}
}

// A folder two libraries share is refreshed in both of them.
func TestJellyfinRefreshSharedFolder(t *testing.T) {
	srv, calls := fakeJellyfin(t, map[string]string{
		"lib-mv":  `{"Items":[{"Id":"mv-1","Path":"/media/shared/Up (2009)/Up.mkv"}]}`,
		"lib-fam": `{"Items":[{"Id":"fam-1","Path":"/media/shared/Up (2009)/Up.mkv"}]}`,
	})
	m, l := jellyfinServer(t, srv.URL)
	if err := l.Tell(context.Background(), m, []Update{{Path: "/media/shared/Up (2009)", Change: Modified}}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(refreshed(t, calls()), ","); got != "lib-mv,lib-fam" {
		t.Fatalf("refreshed %s, want lib-mv,lib-fam", got)
	}
}

// A delete refreshes the library, so Jellyfin drops what is gone.
func TestJellyfinRefreshDeleteRefreshesLibrary(t *testing.T) {
	srv, calls := fakeJellyfin(t, map[string]string{"lib-mv": `{"Items":[{"Id":"mv-1","Path":"/media/movies/Arrival (2016)/a.mkv"}]}`})
	m, l := jellyfinServer(t, srv.URL)
	if err := l.Tell(context.Background(), m, []Update{{Path: "/media/movies/Arrival (2016)", Change: Deleted}}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(refreshed(t, calls()), ","); got != "lib-mv" {
		t.Fatalf("refreshed %s, want lib-mv", got)
	}
}

// Anything uncertain falls back to one full refresh, as before: a folder in
// no movie, TV or music library, a library that will not list its titles,
// or a server that will not list its libraries.
func TestJellyfinRefreshFallsBackToFull(t *testing.T) {
	t.Run("outside every library", func(t *testing.T) {
		srv, calls := fakeJellyfin(t, map[string]string{"lib-tv": `{"Items":[]}`})
		m, l := jellyfinServer(t, srv.URL)
		if err := l.Tell(context.Background(), m, []Update{{Path: "/media/tvshows/A", Change: Created}, {Path: "/elsewhere/B", Change: Created}}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(refreshed(t, calls()), ","); got != "all" {
			t.Fatalf("refreshed %s, want all", got)
		}
	})
	t.Run("a library's own folder", func(t *testing.T) {
		srv, calls := fakeJellyfin(t, nil)
		m, l := jellyfinServer(t, srv.URL)
		if err := l.Tell(context.Background(), m, []Update{{Path: "/media/movies", Change: Created}}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(refreshed(t, calls()), ","); got != "all" {
			t.Fatalf("refreshed %s, want all", got)
		}
	})
	t.Run("titles not listed", func(t *testing.T) {
		srv, calls := fakeJellyfin(t, nil) // /Items answers 500
		m, l := jellyfinServer(t, srv.URL)
		if err := l.Tell(context.Background(), m, []Update{{Path: "/media/tvshows/A", Change: Created}}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(refreshed(t, calls()), ","); got != "all" {
			t.Fatalf("refreshed %s, want all", got)
		}
	})
	t.Run("libraries not listed", func(t *testing.T) {
		w := newWorld(t)
		srv, calls := fakeServer(t, "jellyfin", "") // no /Library/VirtualFolders
		m, err := Add(context.Background(), w.s, w.v, Input{Name: "Jellyfin", Kind: "jellyfin", URL: srv.URL, Token: tok}, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		if err := (&Linker{Store: w.s, Vault: w.v}).Tell(context.Background(), m, []Update{{Path: w.folder(), Change: Created}}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(refreshed(t, calls()), ","); got != "all" {
			t.Fatalf("refreshed %s, want all", got)
		}
	})
}

// A show whose whole library is refreshed in the same batch is not
// refreshed again on its own.
func TestJellyfinRefreshSkipsShowsInARefreshedLibrary(t *testing.T) {
	srv, calls := fakeJellyfin(t, map[string]string{"lib-tv": `{"Items":[{"Id":"sh-1","Path":"/media/tvshows/Pointless"}]}`})
	m, l := jellyfinServer(t, srv.URL)
	if err := l.Tell(context.Background(), m, []Update{
		{Path: "/media/tvshows/Pointless", Change: Created},
		{Path: "/media/tvshows/Brand New Show", Change: Created},
	}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(refreshed(t, calls()), ","); got != "lib-tv" {
		t.Fatalf("refreshed %s, want lib-tv", got)
	}
}

// A TV library of 20,000 shows (an answer far past the 4 MiB read cap of
// other calls) is still read, so a big server keeps the per-show refresh.
func TestJellyfinRefreshBigLibrary(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"Items":[`)
	for i := 0; i < 20000; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"Name":"Show %d","ServerId":"0123456789abcdef0123456789abcdef","Id":"sh-%d","Path":"/media/tvshows/Show %d","Overview":"%s","Type":"Series","IsFolder":true}`, i, i, i, strings.Repeat("x", 200))
	}
	b.WriteString(`],"TotalRecordCount":20000,"StartIndex":0}`)
	if b.Len() <= maxAnswer {
		t.Fatalf("list is only %d bytes", b.Len())
	}
	srv, calls := fakeJellyfin(t, map[string]string{"lib-tv": b.String()})
	m, l := jellyfinServer(t, srv.URL)
	if err := l.Tell(context.Background(), m, []Update{{Path: "/media/tvshows/Show 19999/Season 01", Change: Created}}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(refreshed(t, calls()), ","); got != "sh-19999" {
		t.Fatalf("refreshed %s, want sh-19999", got)
	}
}

// An answer that is not a title list counts as unreadable: full refresh.
func TestJellyfinRefreshOddTitleList(t *testing.T) {
	for _, body := range []string{`[]`, `{"Items":{}}`, `{"Items":[{"Id":1}]}`, `not json`, `{"Items":[`} {
		srv, calls := fakeJellyfin(t, map[string]string{"lib-tv": body})
		m, l := jellyfinServer(t, srv.URL)
		if err := l.Tell(context.Background(), m, []Update{{Path: "/media/tvshows/A", Change: Created}}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(refreshed(t, calls()), ","); got != "all" {
			t.Errorf("%s: refreshed %s, want all", body, got)
		}
	}
}

// A mixed library sharing a folder with a TV library is refreshed too, and a
// trailing slash on the changed folder changes nothing.
func TestJellyfinRefreshMixedLibraryAndSlash(t *testing.T) {
	srv, calls := fakeJellyfin(t, map[string]string{"lib-tv": `{"Items":[{"Id":"sh-1","Path":"/media/shared-tv/Pointless"}]}`})
	m, l := jellyfinServer(t, srv.URL)
	if err := l.Tell(context.Background(), m, []Update{{Path: "/media/shared-tv/Pointless/", Change: Created}, {Path: "/media/home/Party", Change: Created}}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(refreshed(t, calls()), ","); got != "sh-1,lib-mix,lib-home" {
		t.Fatalf("refreshed %s, want sh-1,lib-mix,lib-home", got)
	}
}

// A show refresh Jellyfin refuses (the show was removed meanwhile) does not
// stop the others, and the batch ends with a full refresh to make up for it.
func TestJellyfinRefreshOneRefused(t *testing.T) {
	srv, calls := fakeJellyfin(t, map[string]string{"lib-tv": `{"Items":[{"Id":"gone","Path":"/media/tvshows/A"},{"Id":"sh-2","Path":"/media/tvshows/B"}]}`})
	m, l := jellyfinServer(t, srv.URL)
	if err := l.Tell(context.Background(), m, []Update{{Path: "/media/tvshows/A", Change: Created}, {Path: "/media/tvshows/B", Change: Created}}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(refreshed(t, calls()), ","); got != "gone,sh-2,all" {
		t.Fatalf("refreshed %s, want gone,sh-2,all", got)
	}
}

// A new album, or a loose file in the artist folder, refreshes the music
// library: the artist's own refresh would miss it.
func TestJellyfinRefreshNewAlbum(t *testing.T) {
	for _, p := range []string{"/media/music/Some Artist/New Album", "/media/music/Some Artist", "/media/music/New Artist/First"} {
		srv, calls := fakeJellyfin(t, map[string]string{
			"lib-mu": `{"Items":[{"Id":"ar-1","Path":"/media/music/Some Artist"}]}`,
			"ar-1":   `{"Items":[{"Id":"al-1","Path":"/media/music/Some Artist/Old Album"}]}`,
		})
		m, l := jellyfinServer(t, srv.URL)
		if err := l.Tell(context.Background(), m, []Update{{Path: p, Change: Created}}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(refreshed(t, calls()), ","); got != "lib-mu" {
			t.Errorf("%s: refreshed %s, want lib-mu", p, got)
		}
	}
}

// Emby keeps the path report alone.
func TestEmbyGetsNoRefresh(t *testing.T) {
	w := newWorld(t)
	srv, calls := fakeServer(t, "emby", "")
	m, err := Add(context.Background(), w.s, w.v, Input{Name: "Emby", Kind: "emby", URL: srv.URL, Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if err := (&Linker{Store: w.s, Vault: w.v}).Tell(context.Background(), m, []Update{{Path: w.folder(), Change: Created}}); err != nil {
		t.Fatal(err)
	}
	if cs := calls(); len(cs) != 1 || cs[0].path != "/Library/Media/Updated" {
		t.Fatalf("calls %+v", cs)
	}
}

func TestUnder(t *testing.T) {
	for _, c := range []struct {
		p, dir string
		want   bool
	}{
		{"/media/tv/Show", "/media/tv", true},
		{"/media/tv/Show", "/media/tv/", true},
		{"/media/tvshows/Show", "/media/tv", false},
		{"/media/tv", "/media/tv", false},
		{`D:\TV\Show`, `D:\TV`, true},
		{"/x", "", false},
		{"/x", "/", false},
	} {
		if got := under(c.p, c.dir); got != c.want {
			t.Errorf("under(%q, %q) = %v, want %v", c.p, c.dir, got, c.want)
		}
	}
}
