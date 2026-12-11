package arrapi

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// downMetadata fails every call, like a metadata server that cannot be reached.
type downMetadata struct{}

func (downMetadata) Search(context.Context, string, int) ([]metadata.Movie, error) {
	return nil, errors.New("metadata down")
}
func (downMetadata) Movie(context.Context, string) (metadata.Movie, error) {
	return metadata.Movie{}, errors.New("metadata down")
}

// A movie in the Library is found by TMDB or IMDb id without asking the
// metadata server, in every form Radarr takes (#1585).
func TestLookupByIDFindsLibraryMovieFirst(t *testing.T) {
	h := newHookRig(t)
	l := h.library()
	h.exec(`UPDATE titles SET source_ids = '{"tmdb":"693134","imdb":"tt15239678"}' WHERE id = ?`, l.movie)
	rad := Radarr(Deps{Store: h.st, Secrets: h.vault, Metadata: downMetadata{}})
	for _, p := range []string{"movie/lookup/tmdb?tmdbId=693134", "movie/lookup/imdb?imdbId=tt15239678", "Movie/Lookup/IMDB?imdbid=TT15239678",
		"movie/lookup?term=imdb:tt15239678", "movie/lookup?term=tmdbid:693134", "movie/lookup?term=imdbId:%20tt15239678"} {
		rec := serveGET(rad, "/radarr/api/v3/"+p)
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", p, rec.Code, rec.Body)
		}
		var v any
		_ = json.Unmarshal(rec.Body.Bytes(), &v)
		if l, ok := v.([]any); ok {
			if len(l) != 1 {
				t.Fatalf("%s: %s", p, rec.Body)
			}
			v = l[0]
		} else if strings.Contains(p, "term=") {
			t.Fatalf("%s: term lookup must answer a list: %s", p, rec.Body)
		}
		if m := v.(map[string]any); m["id"] != float64(l.movie) {
			t.Fatalf("%s: %v", p, m)
		}
	}
	// An empty or non-tt IMDb id finds nothing, even beside a stored empty
	// id, and never calls the metadata server.
	h.exec(`UPDATE titles SET source_ids = '{"tmdb":"1","imdb":""}' WHERE id = ?`, l.show)
	for _, p := range []string{"movie/lookup/imdb?imdbId=", "movie/lookup/imdb?imdbId=abc", "movie/lookup/imdb", "movie/lookup/tmdb?tmdbId=0"} {
		if rec := serveGET(rad, "/radarr/api/v3/"+p); rec.Code != 404 {
			t.Fatalf("%s: %d %s", p, rec.Code, rec.Body)
		}
	}
	h.exec(`UPDATE titles SET kind = 'movie' WHERE id = ?`, l.show)
	if rec := serveGET(rad, "/radarr/api/v3/movie/lookup?term=imdb:"); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("empty imdb term: %d %s", rec.Code, rec.Body)
	}
	// Not in the Library, the metadata error still shows.
	if rec := serveGET(rad, "/radarr/api/v3/movie/lookup/imdb?imdbId=tt0000001"); rec.Code != 500 {
		t.Fatalf("down metadata: %d %s", rec.Code, rec.Body)
	}
}
