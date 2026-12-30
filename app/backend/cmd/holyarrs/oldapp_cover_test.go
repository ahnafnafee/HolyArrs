package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// TestOldAppCoverLostComesBack: a poster the artwork cache dropped is
// fetched again when Bazarr or a phone app asks for the cover.
func TestOldAppCoverLostComesBack(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	pics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("\xff\xd8\xff\xe0 a poster"))
	}))
	defer pics.Close()
	url := pics.URL + "/t/p/w342/show.jpg"
	name := library.ArtworkName(url)
	if err := s.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, artwork, poster_url, metadata_source, why_added, state)
			VALUES ('2026-01-01T00:00:00Z', '{"type":"system"}', '2026-01-01T00:00:00Z', '{"type":"system"}', 'show', 'A', 'a', '{}', ?, ?, 'tmdb', 'by_hand', 'active')`,
			`["poster:`+name+`"]`, url)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	a := &handlers{s: services{Library: &library.Service{Store: s,
		Artwork: &library.ArtworkCache{Dir: filepath.Join(t.TempDir(), "art"), Allowed: []string{pics.URL + "/"}, HTTP: pics.Client()}}}}
	for _, tc := range []struct {
		name string
		want int
	}{{name, http.StatusOK}, {library.ArtworkName("nobody"), http.StatusNotFound}} {
		rec := httptest.NewRecorder()
		a.oldAppPicture(rec, httptest.NewRequest(http.MethodGet, "/sonarr/MediaCover/1/poster.jpg", nil), "poster:"+tc.name, 0)
		if rec.Code != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
}
