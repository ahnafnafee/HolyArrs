package discover

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

const lostMBID = "a3cb23fc-acd3-4ce0-8f36-1e5aa6a18432"

// lostWorld is a Library with an empty artwork cache and a picture server.
type lostWorld struct {
	t     *testing.T
	store *database.Store
	pics  string
	asked atomic.Int32
	mux   *http.ServeMux
}

func newLostWorld(t *testing.T) *lostWorld {
	t.Helper()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	w := &lostWorld{t: t, store: s, mux: http.NewServeMux()}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.asked.Add(1)
		rw.Header().Set("Content-Type", "image/jpeg")
		_, _ = rw.Write([]byte("\xff\xd8\xff\xe0" + r.URL.Path))
	}))
	t.Cleanup(srv.Close)
	w.pics = srv.URL
	lib := &library.Service{Store: s, ImageServer: srv.URL + "/metadata/v1/img",
		Artwork: &library.ArtworkCache{Dir: filepath.Join(t.TempDir(), "art"), Allowed: []string{srv.URL + "/"}, HTTP: srv.Client()}}
	var misses ArtworkBudget
	w.mux.HandleFunc("GET /api/v1/artwork/{name}", func(rw http.ResponseWriter, r *http.Request) { LibraryArtwork(rw, r, lib, &misses) })
	return w
}

// add saves a title that shows pictures whose files are not in the cache.
func (w *lostWorld) add(kind, state, artwork, backdrop, logo, posterURL string) {
	w.t.Helper()
	if err := w.store.Write(w.t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, artwork, backdrop, logo, poster_url, metadata_source, why_added, state)
			VALUES ('2026-01-01T00:00:00Z', '{"type":"system"}', '2026-01-01T00:00:00Z', '{"type":"system"}', ?, 'A', 'a', ?, ?, ?, ?, ?, 'musicbrainz', 'by_hand', ?)`,
			kind, `{"musicbrainz":"`+lostMBID+`"}`, artwork, backdrop, logo, posterURL, state)
		return err
	}); err != nil {
		w.t.Fatal(err)
	}
}

// ask requests a picture and answers the status and the source path the bytes came from.
func (w *lostWorld) ask(name string) (int, string) {
	rec := httptest.NewRecorder()
	w.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/artwork/"+name, nil))
	if rec.Code != http.StatusOK {
		return rec.Code, ""
	}
	return rec.Code, strings.TrimPrefix(rec.Body.String(), "\xff\xd8\xff\xe0")
}

func (w *lostWorld) saved(col string) string {
	w.t.Helper()
	var v string
	if err := w.store.Read().QueryRow("SELECT " + col + " FROM titles").Scan(&v); err != nil {
		w.t.Fatal(err)
	}
	return v
}

func oldName(kind string) string {
	return library.ArtworkName("https://old.test/img/" + kind + ".webp")
}

// route: GET /api/v1/artwork/{name}
// A page asks for an artist's pictures one after the other by the names it
// was given; each comes back, for one download each, also when the source's
// address changed. Asked again by the same name, large and small, it answers
// from disk, and the artist is not changed.
func TestArtworkLostOneByOne(t *testing.T) {
	t.Parallel()
	w := newLostWorld(t)
	w.add("artist", "active", `["poster:`+oldName("artist")+`"]`, "/api/v1/artwork/"+oldName("wide"), "/api/v1/artwork/"+oldName("logo"), "")
	for i, tc := range []struct{ kind, file string }{{"artist", "500.webp"}, {"logo", "1200.png"}, {"wide", "1920.webp"}} {
		code, from := w.ask(oldName(tc.kind))
		if want := "/metadata/v1/img/" + tc.kind + "/" + lostMBID + "/" + tc.file; code != http.StatusOK || from != want {
			t.Errorf("%s: %d from %q", tc.kind, code, from)
		}
		if got := w.asked.Load(); got != int32(i+1) {
			t.Errorf("%s: %d downloads so far, want %d", tc.kind, got, i+1)
		}
	}
	for i := range ArtworkMissesPerMinute + 1 {
		if code, _ := w.ask(oldName("artist") + []string{"", "?size=250"}[i%2]); code != http.StatusOK {
			t.Fatalf("ask %d by the same name: %d", i+2, code)
		}
	}
	if got := w.asked.Load(); got != 3 {
		t.Errorf("%d downloads in the end, want 3", got)
	}
	if at := w.saved("updated_at"); at != "2026-01-01T00:00:00Z" {
		t.Errorf("a page view changed the artist at %s", at)
	}
}

// route: GET /api/v1/artwork/{name}
// The photo comes back beside a plugin's background.
func TestArtworkLostBesidePluginBackdrop(t *testing.T) {
	t.Parallel()
	w := newLostWorld(t)
	w.add("artist", "active", `["backdrop:`+oldName("plugin")+`","poster:`+oldName("artist")+`"]`, "", "", "")
	if code, from := w.ask(oldName("artist")); code != http.StatusOK || !strings.Contains(from, "/artist/") {
		t.Errorf("photo: %d from %q", code, from)
	}
}

// route: GET /api/v1/artwork/{name}
// A name no title shows asks nobody and leaves the person's miss budget alone.
func TestArtworkUnknownNameIsFree(t *testing.T) {
	t.Parallel()
	w := newLostWorld(t)
	w.add("artist", "active", `["poster:`+oldName("artist")+`"]`, "", "", "")
	for range ArtworkMissesPerMinute + 1 {
		if code, _ := w.ask(oldName("nobody")); code != http.StatusNotFound {
			t.Fatalf("unknown name: %d", code)
		}
	}
	if n := w.asked.Load(); n != 0 {
		t.Errorf("asked the source %d times", n)
	}
	if code, _ := w.ask(oldName("artist")); code != http.StatusOK {
		t.Errorf("lost photo after many unknown names: %d", code)
	}
}

// route: GET /api/v1/artwork/{name}
// A movie's or show's lost poster comes back from its saved address, and the title is not changed.
func TestArtworkLostMovieAndShowPoster(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"movie", "show"} {
		w := newLostWorld(t)
		url := w.pics + "/t/p/w342/" + kind + ".jpg"
		w.add(kind, "active", `["poster:`+library.ArtworkName(url)+`"]`, "", "", url)
		if code, from := w.ask(library.ArtworkName(url)); code != http.StatusOK || from != "/t/p/w342/"+kind+".jpg" {
			t.Errorf("%s: %d from %q", kind, code, from)
		}
		if at := w.saved("updated_at"); at != "2026-01-01T00:00:00Z" {
			t.Errorf("%s: written at %s", kind, at)
		}
	}
}

// route: GET /api/v1/artwork/{name}
// A lost poster that did not come from the saved address (a plugin's, one
// from Plex) is not swapped for another picture, and a removed title gets nothing.
func TestArtworkLostStaysNotFound(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ kind, state string }{"plugin's poster": {"movie", "active"}, "removed artist": {"artist", "removed"}} {
		w := newLostWorld(t)
		art := `["poster:` + oldName("x") + `"]`
		w.add(tc.kind, tc.state, art, "", "", w.pics+"/t/p/w342/other.jpg")
		if code, _ := w.ask(oldName("x")); code != http.StatusNotFound || w.asked.Load() != 0 || w.saved("artwork") != art {
			t.Errorf("%s: %d, asked %d, saved %s", name, code, w.asked.Load(), w.saved("artwork"))
		}
	}
}
