package migrate

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A Lidarr whose whole album list is too big is read one artist at a time.
func TestAlbumsReadPerArtist(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		id := r.URL.Query().Get("artistId")
		if id == "" {
			t.Fatal("asked for every album at once")
		}
		fmt.Fprintf(w, `[{"id":%s0,"artistId":%s,"title":"a"}]`, id, id)
	}))
	defer srv.Close()
	c, err := newAPIClient(Source{Kind: Lidarr, URL: srv.URL, AllowLocal: true, Limits: Limits{MaxAnswer: 4096}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := (arrReader{kind: Lidarr}).albumsByArtist(context.Background(), c, []map[string]any{{"id": float64(1)}, {"id": float64(2)}})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(got.([]any)); n != 2 {
		t.Fatalf("want 2 albums, got %d", n)
	}
}

// One artist whose albums, with every release, pass the answer limit is
// still read, keeping each album's watched edition.
func TestBigDiscographyRead(t *testing.T) {
	const album, release = "0b1c2d3e-0000-4000-8000-%012d", "9f8e7d6c-0000-4000-8000-000000000001"
	other := `{"foreignReleaseId":"9f8e7d6c-0000-4000-8000-000000000002","monitored":false,"media":[{"mediumFormat":"` + strings.Repeat("x", 300) + `"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/system/status":
			fmt.Fprint(w, `{"appName":"Lidarr","version":"2.9.6"}`)
		case "/api/v1/artist":
			fmt.Fprint(w, `[{"id":1,"artistName":"A","foreignArtistId":"5b11f4ce-a62d-471e-81fc-a69a8278c7da","path":"/music/A"}]`)
		case "/api/v1/album":
			var b strings.Builder
			for i := 0; i < 40; i++ {
				if i > 0 {
					b.WriteString(",")
				}
				fmt.Fprintf(&b, `{"id":%d,"artistId":1,"foreignAlbumId":"`+album+`","monitored":true,"releases":[%s,{"foreignReleaseId":"%s","monitored":true}]}`, i+1, i, other, release)
			}
			fmt.Fprintf(w, "[%s]", b.String())
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s, err := (arrReader{kind: Lidarr}).Read(context.Background(), Source{Kind: Lidarr, URL: srv.URL, Key: "k", AllowLocal: true, Limits: Limits{MaxAnswer: 4096}})
	if err != nil {
		t.Fatal(err)
	}
	got := s.Titles[0].MusicAlbums
	if len(got) != 40 || got[0].WatchedEdition != release {
		t.Fatalf("want 40 albums watching %s, got %d: %+v", release, len(got), got[:min(len(got), 1)])
	}
}
