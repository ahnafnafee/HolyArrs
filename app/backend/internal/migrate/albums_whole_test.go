package migrate

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeLidarr serves two artists; album answers the album list (whole when
// artistID is "").
func fakeLidarr(t *testing.T, album func(w http.ResponseWriter, r *http.Request, artistID string)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/system/status":
			fmt.Fprint(w, `{"appName":"Lidarr","version":"2.9.6"}`)
		case "/api/v1/artist":
			fmt.Fprint(w, `[{"id":1,"artistName":"A","foreignArtistId":"5b11f4ce-a62d-471e-81fc-a69a8278c7da","path":"/music/A"},`+
				`{"id":2,"artistName":"B","foreignArtistId":"6b11f4ce-a62d-471e-81fc-a69a8278c7da","path":"/music/B"}]`)
		case "/api/v1/album":
			album(w, r, r.URL.Query().Get("artistId"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func albumJSON(id int, artist string) string {
	return fmt.Sprintf(`{"id":%d,"artistId":%s,"foreignAlbumId":"0b1c2d3e-0000-4000-8000-%012d","monitored":true,"title":"%s",`+
		`"releases":[{"foreignReleaseId":"9f8e7d6c-0000-4000-8000-%012d","monitored":true}]}`, id, artist, id, strings.Repeat("t", 200), id)
}

func countAlbums(s *Snapshot) int {
	n := 0
	for _, ti := range s.Titles {
		for _, a := range ti.MusicAlbums {
			if a.WatchedEdition != "" {
				n++
			}
		}
	}
	return n
}

// A whole album list past MaxAnswer is still read in one call.
func TestAlbumsWholeListStreamed(t *testing.T) {
	var perArtist atomic.Int32
	srv := fakeLidarr(t, func(w http.ResponseWriter, r *http.Request, artist string) {
		if artist != "" {
			perArtist.Add(1)
		}
		var rows []string
		for i := 1; i <= 60; i++ {
			rows = append(rows, albumJSON(i, fmt.Sprint(1+i%2)))
		}
		fmt.Fprintf(w, "[%s]", strings.Join(rows, ","))
	})
	s, err := (arrReader{kind: Lidarr}).Read(context.Background(), Source{Kind: Lidarr, URL: srv.URL, Key: "k", AllowLocal: true, Limits: Limits{MaxAnswer: 4096}})
	if err != nil {
		t.Fatal(err)
	}
	if n := countAlbums(s); n != 60 || perArtist.Load() != 0 {
		t.Fatalf("want 60 albums in one call, got %d albums and %d per-artist calls", n, perArtist.Load())
	}
}

// A Lidarr too slow to start its whole album list is read artist by artist.
func TestAlbumsSlowWholeListFallsBack(t *testing.T) {
	srv := fakeLidarr(t, func(w http.ResponseWriter, r *http.Request, artist string) {
		if artist == "" {
			select {
			case <-time.After(5 * time.Second):
			case <-r.Context().Done():
			}
			return
		}
		fmt.Fprintf(w, "[%s]", albumJSON(10+len(artist), artist))
	})
	s, err := (arrReader{kind: Lidarr}).Read(context.Background(), Source{Kind: Lidarr, URL: srv.URL, Key: "k", AllowLocal: true, Limits: Limits{Timeout: time.Second}})
	if err != nil {
		t.Fatal(err)
	}
	if n := countAlbums(s); n != 2 {
		t.Fatalf("want 2 albums read per artist, got %d", n)
	}
}

// Odd entries are skipped and a wrong key still fails as a wrong key.
func TestAlbumsOddEntriesAndBadKey(t *testing.T) {
	srv := fakeLidarr(t, func(w http.ResponseWriter, r *http.Request, artist string) {
		fmt.Fprintf(w, `[1,"x",null,{},%s]`, albumJSON(7, "1"))
	})
	s, err := (arrReader{kind: Lidarr}).Read(context.Background(), Source{Kind: Lidarr, URL: srv.URL, Key: "k", AllowLocal: true})
	if err != nil {
		t.Fatal(err)
	}
	if n := countAlbums(s); n != 1 {
		t.Fatalf("want 1 album, got %d", n)
	}
	bad := fakeLidarr(t, func(w http.ResponseWriter, r *http.Request, artist string) { w.WriteHeader(http.StatusUnauthorized) })
	if _, err := (arrReader{kind: Lidarr}).Read(context.Background(), Source{Kind: Lidarr, URL: bad.URL, Key: "k", AllowLocal: true}); err == nil {
		t.Fatal("want an error for a refused album list")
	}
}

// cutOff starts a list answer and drops the connection partway.
func cutOff(w http.ResponseWriter) {
	conn, buf, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	fmt.Fprint(buf, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 100000\r\n\r\n[")
	fmt.Fprint(buf, albumJSON(1, "1"))
	buf.Flush()
	conn.Close()
}

// A whole list cut off partway is read artist by artist; a cut-off artist
// list fails the read instead of importing no albums.
func TestAlbumsCutOff(t *testing.T) {
	srv := fakeLidarr(t, func(w http.ResponseWriter, r *http.Request, artist string) {
		if artist == "" {
			cutOff(w)
			return
		}
		fmt.Fprintf(w, "[%s]", albumJSON(10+len(artist), artist))
	})
	s, err := (arrReader{kind: Lidarr}).Read(context.Background(), Source{Kind: Lidarr, URL: srv.URL, Key: "k", AllowLocal: true})
	if err != nil {
		t.Fatal(err)
	}
	if n := countAlbums(s); n != 2 {
		t.Fatalf("want 2 albums read per artist, got %d", n)
	}
	broken := fakeLidarr(t, func(w http.ResponseWriter, r *http.Request, artist string) { cutOff(w) })
	_, err = (arrReader{kind: Lidarr}).Read(context.Background(), Source{Kind: Lidarr, URL: broken.URL, Key: "k", AllowLocal: true})
	if !errors.Is(err, ErrUnreachable) {
		t.Fatalf("want the read to fail as cut off, got %v", err)
	}
}
