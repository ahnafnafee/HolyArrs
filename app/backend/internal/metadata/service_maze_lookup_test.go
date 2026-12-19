package metadata

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
)

// A TVDB or IMDb id on the server's TVMaze: the server's lookup names the
// TVMaze show, which is then read by its own id. A server without the
// lookup (400) or one that knows no show (404) finds nothing, so the
// caller can fall back.
func TestServiceTVMazeLookupByOutsideID(t *testing.T) {
	cases := []struct {
		id, path string
		status   int
		wantErr  error
	}{
		{"tvdb:121361", "/metadata/v1/shows/tvmaze/by-tvdb/121361", 200, nil},
		{"imdb:tt0944947", "/metadata/v1/shows/tvmaze/by-imdb/tt0944947", 200, nil},
		{"tvdb:121361", "/metadata/v1/shows/tvmaze/by-tvdb/121361", 400, ErrShowNotFound},
		{"tvdb:121361", "/metadata/v1/shows/tvmaze/by-tvdb/121361", 404, ErrShowNotFound},
		{"tvdb:121361", "/metadata/v1/shows/tvmaze/by-tvdb/121361", 503, ErrServiceUnavailable},
		{"tvdb:abc", "", 0, ErrShowNotFound},
		{"imdb:0944947", "", 0, ErrShowNotFound},
	}
	for _, c := range cases {
		t.Run(c.id+"/"+http.StatusText(c.status), func(t *testing.T) {
			var calls atomic.Int32
			s := testService(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				switch r.URL.Path {
				case c.path:
					if c.status != 200 {
						w.WriteHeader(c.status)
						return
					}
					serviceReply(w, "tvmaze", c.id, map[string]any{"source": "tvmaze", "source_id": "82", "kind": "show"})
				case "/metadata/v1/shows/tvmaze/82":
					serviceReply(w, "tvmaze", "82", normalizedItem("tvmaze", "82", "show", map[string]any{
						"id": 82, "name": "Game of Thrones", "externals": map[string]any{"thetvdb": 121361, "imdb": "tt0944947"},
						"_embedded": map[string]any{"episodes": []any{}}}))
				default:
					t.Errorf("asked %s", r.URL.Path)
					w.WriteHeader(404)
				}
			})
			got, err := s.Shows("tvmaze", nil).Show(context.Background(), c.id)
			if c.wantErr != nil {
				if !errors.Is(err, c.wantErr) {
					t.Fatalf("err %v", err)
				}
				if c.path == "" && calls.Load() != 0 {
					t.Fatal("bad id reached the server")
				}
				return
			}
			if err != nil || got.Source != "tvmaze" || got.IDs["tvmaze"] != "82" || got.IDs["tvdb"] != "121361" {
				t.Fatalf("show %+v %v", got, err)
			}
		})
	}
}
