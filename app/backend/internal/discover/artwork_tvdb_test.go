package discover

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// TheTVDB's pictures reach the browser through the artwork cache: fetched
// once from artworks.thetvdb.com, then served from disk (#1488).
// route: GET /api/v1/artwork/tvdb
func TestTVDBArtworkRelay(t *testing.T) {
	var asked atomic.Int32
	var got string
	c := &library.ArtworkCache{Dir: t.TempDir(), Allowed: library.PictureSources("https://api.example.test"),
		HTTP: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			asked.Add(1)
			got = r.URL.String()
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"image/jpeg"}},
				Body: io.NopCloser(strings.NewReader("\xff\xd8\xff\xe0poster\xff\xd9")), Request: r}, nil
		})}}
	var budget ArtworkBudget
	m := http.NewServeMux()
	m.HandleFunc("GET /api/v1/artwork/tvdb", func(w http.ResponseWriter, r *http.Request) { TVDBArtwork(w, r, c, &budget) })
	srv := httptest.NewServer(m)
	defer srv.Close()
	for range 2 {
		res, err := http.Get(srv.URL + "/api/v1/artwork/tvdb?p=" + url.QueryEscape("banners/posters/76479-3.jpg"))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || !strings.Contains(string(b), "poster") {
			t.Fatalf("%d %q", res.StatusCode, b)
		}
	}
	if asked.Load() != 1 || got != "https://artworks.thetvdb.com/banners/posters/76479-3.jpg" {
		t.Fatalf("asked %d times, last %s", asked.Load(), got)
	}
	for _, p := range []string{"", "banners/../a.jpg", "banners//a.jpg", "/banners/a.jpg", "banners/a.exe", "x/a.jpg",
		"banners/a.jpg?x=1", "banners/@evil.test/a.jpg", "banners/%2e%2e/a.jpg", "banners/a.jpg/", "banners/" + strings.Repeat("a", 200) + ".jpg"} {
		res, err := http.Get(srv.URL + "/api/v1/artwork/tvdb?p=" + url.QueryEscape(p))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 404 {
			t.Errorf("%q: %d", p, res.StatusCode)
		}
	}
	if asked.Load() != 1 {
		t.Fatalf("a refused path reached TheTVDB (%d asks)", asked.Load())
	}
	rec := httptest.NewRecorder()
	TVDBArtwork(rec, httptest.NewRequest("GET", "/api/v1/artwork/tvdb?p=banners/a.jpg", nil), nil, &budget)
	if rec.Code != 404 {
		t.Fatal("no cache:", rec.Code)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
