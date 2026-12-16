package mediaservers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// fakeArtwork is a Library whose pictures are in memory.
type fakeArtwork struct {
	shown map[string]string // "title kind" -> mark
	sets  int
}

func (f *fakeArtwork) TitlePicture(_ context.Context, id int64, kind string) (string, func(context.Context) ([]byte, error), error) {
	mark := f.shown[fmt.Sprint(id, kind)]
	return mark, func(context.Context) ([]byte, error) { return []byte("\xff\xd8\xff" + mark), nil }, nil
}

func (f *fakeArtwork) SetServerPicture(_ context.Context, id int64, kind string, pic []byte, _ domain.Actor) (string, error) {
	f.sets++
	f.shown[fmt.Sprint(id, kind)] = string(pic)
	return string(pic), nil
}

// artworkPlex is a Plex server with one movie (key 50) that records what is
// uploaded to it.
type artworkPlex struct {
	mu      sync.Mutex
	thumb   string
	uploads []string // "path body"
	locks   []string
}

func artworkWorld(t *testing.T) (*world, *artworkPlex, *fakeArtwork, *Linker, int64) {
	t.Helper()
	w := newWorld(t)
	movie, _ := watchTitles(t, w)
	p := &artworkPlex{thumb: "/thumb/1"}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		switch {
		case r.URL.Path == "/library/sections":
			_, _ = io.WriteString(rw, `<MediaContainer><Directory key="1" type="movie" title="Movies"/></MediaContainer>`)
		case r.Method == http.MethodPut && r.URL.Path == "/library/sections/1/all":
			q := r.URL.Query()
			p.locks = append(p.locks, q.Get("id")+" "+q.Get("type")+" thumb="+q.Get("thumb.locked")+" art="+q.Get("art.locked"))
		case r.URL.Path == "/library/sections/1/all":
			_, _ = io.WriteString(rw, `<MediaContainer><Video ratingKey="50" thumb="`+p.thumb+`" art="/art/1"><Guid id="tmdb://603"/></Video></MediaContainer>`)
		case r.URL.Path == "/photo/:/transcode":
			_, _ = io.WriteString(rw, "plex:"+r.URL.Query().Get("url"))
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/library/metadata/50/"):
			b, _ := io.ReadAll(r.Body)
			p.uploads = append(p.uploads, r.URL.Path+" "+string(b[3:])+" "+r.Header.Get("Content-Type"))
		default:
			rw.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	if _, err := Add(context.Background(), w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: srv.URL, Token: tok}, domain.System); err != nil {
		t.Fatal(err)
	}
	f := &fakeArtwork{shown: map[string]string{}}
	return w, p, f, &Linker{Store: w.s, Vault: w.v, Art: f}, movie
}

func artworkPass(t *testing.T, w *world, l *Linker, mode string) {
	t.Helper()
	if err := SaveArtworkMode(context.Background(), w.s, mode, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := l.ArtworkPass(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestArtworkOffCopiesNothing(t *testing.T) {
	w, p, f, l, _ := artworkWorld(t)
	artworkPass(t, w, l, ArtworkOff)
	if f.sets != 0 || len(p.uploads) != 0 {
		t.Fatal(f.sets, p.uploads)
	}
}

// Plex's pictures are taken once, and again only when Plex's change.
func TestArtworkFromPlex(t *testing.T) {
	w, p, f, l, movie := artworkWorld(t)
	artworkPass(t, w, l, ArtworkFromPlex)
	artworkPass(t, w, l, ArtworkFromPlex)
	if f.sets != 2 || f.shown[fmt.Sprint(movie, "poster")] != "plex:/thumb/1" || f.shown[fmt.Sprint(movie, "backdrop")] != "plex:/art/1" {
		t.Fatal(f.sets, f.shown)
	}
	p.mu.Lock()
	p.thumb = "/thumb/2"
	p.mu.Unlock()
	artworkPass(t, w, l, ArtworkFromPlex)
	if f.sets != 3 || f.shown[fmt.Sprint(movie, "poster")] != "plex:/thumb/2" {
		t.Fatal(f.sets, f.shown)
	}
}

// HolyArrs' pictures are uploaded once, and again only when they change.
func TestArtworkToPlex(t *testing.T) {
	w, p, f, l, movie := artworkWorld(t)
	f.shown[fmt.Sprint(movie, "poster")] = "a"
	artworkPass(t, w, l, ArtworkToPlex)
	artworkPass(t, w, l, ArtworkToPlex)
	f.shown[fmt.Sprint(movie, "poster")] = "b"
	f.shown[fmt.Sprint(movie, "backdrop")] = "c"
	artworkPass(t, w, l, ArtworkToPlex)
	want := []string{"/library/metadata/50/posters a image/jpeg", "/library/metadata/50/posters b image/jpeg", "/library/metadata/50/arts c image/jpeg"}
	if strings.Join(p.uploads, "|") != strings.Join(want, "|") || f.sets != 0 {
		t.Fatal(p.uploads)
	}
	// Each picture sent is locked, so Plex's own refresh keeps it.
	if locks := strings.Join(p.locks, "|"); locks != "50 1 thumb=1 art=|50 1 thumb=1 art=|50 1 thumb= art=1" {
		t.Fatal(locks)
	}
}
