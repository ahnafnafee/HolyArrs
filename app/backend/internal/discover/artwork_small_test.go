package discover

import (
	"bytes"
	"database/sql"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// route: GET /api/v1/artwork/{name}
// ?size=250 answers the stored Library picture's small copy (for thumbnails); without it, the picture as stored.
func TestArtworkSmallCopy(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	art := &library.ArtworkCache{Dir: filepath.Join(t.TempDir(), "art")}
	if err := os.MkdirAll(art.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1000, 1500)), nil); err != nil {
		t.Fatal(err)
	}
	name := "0123456789abcdef0123456789abcdef.jpg"
	if err := os.WriteFile(filepath.Join(art.Dir, name), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	q := jobs.New(s, jobs.Options{})
	lib := &library.Service{Store: s, Queue: q, Artwork: art}
	var misses ArtworkBudget
	m := http.NewServeMux()
	m.HandleFunc("GET /api/v1/artwork/{name}", func(w http.ResponseWriter, r *http.Request) { LibraryArtwork(w, r, lib, &misses) })
	srv := httptest.NewServer(m)
	defer srv.Close()
	get := func(path string) (int, int, string) {
		resp, err := http.Get(srv.URL + path)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s: %v %v", path, err, resp)
		}
		defer resp.Body.Close()
		cfg, _, err := image.DecodeConfig(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return cfg.Width, cfg.Height, resp.Header.Get("Cache-Control")
	}
	if w, h, _ := get("/api/v1/artwork/" + name); w != 1000 || h != 1500 {
		t.Fatalf("stored %dx%d", w, h)
	}
	if w, h, cc := get("/api/v1/artwork/" + name + "?size=250"); max(w, h) != 250 || cc != "private, max-age=86400" {
		t.Fatalf("small %dx%d %q", w, h, cc)
	}
}

// route: GET /api/v1/artwork/{name}
// An artist's photo the cache dropped is fetched again when a page asks; a name no artist shows is 404.
func TestArtworkLostArtistPhoto(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	photo := []byte("\xff\xd8\xff\xe0 a photo")
	pics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if filepath.Base(r.URL.Path) != "500.webp" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/webp")
		_, _ = w.Write(photo)
	}))
	defer pics.Close()
	name := "0123456789abcdef0123456789abcdef.webp"
	if err := s.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, artwork, metadata_source, why_added, state)
			VALUES ('2026-01-01T00:00:00Z', '{"type":"system"}', '2026-01-01T00:00:00Z', '{"type":"system"}', 'artist', 'A', 'a', '{"musicbrainz":"a3cb23fc-acd3-4ce0-8f36-1e5aa6a18432"}', ?, 'musicbrainz', 'by_hand', 'active')`,
			`["poster:`+name+`"]`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	lib := &library.Service{Store: s, ImageServer: pics.URL + "/metadata/v1/img",
		Artwork: &library.ArtworkCache{Dir: filepath.Join(t.TempDir(), "art"), Allowed: []string{pics.URL + "/"}, HTTP: pics.Client()}}
	var misses ArtworkBudget
	m := http.NewServeMux()
	m.HandleFunc("GET /api/v1/artwork/{name}", func(w http.ResponseWriter, r *http.Request) { LibraryArtwork(w, r, lib, &misses) })
	for path, want := range map[string]int{name: http.StatusOK, "ffff" + name[4:]: http.StatusNotFound} {
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/artwork/"+path, nil))
		if rec.Code != want || want == http.StatusOK && !bytes.Equal(rec.Body.Bytes(), photo) {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Body)
		}
	}
}
