package music

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// An artist photo found once keeps answering from disk after a restart with
// Deezer and MusicBrainz unreachable, and a page never waits on a lookup.
func TestOwnKeysArtistPhotoOffline(t *testing.T) {
	t.Parallel()
	db, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	q := jobs.New(db, jobs.Options{})
	const mbid = "6e3d6e70-2f11-4732-a789-4a9d608ef24a"
	photo := metadata.DeezerImages + "/images/artist/odjb.jpg"
	var down atomic.Bool
	var slow atomic.Bool
	client := &http.Client{Transport: ownArtTransport(func(r *http.Request) (*http.Response, error) {
		if down.Load() {
			return nil, errors.New("network down")
		}
		if slow.Load() {
			time.Sleep(2 * time.Second)
		}
		rec := httptest.NewRecorder()
		switch r.URL.Host {
		case "musicbrainz.org":
			_, _ = rec.WriteString(`{"relations":[{"url":{"resource":"https://www.deezer.com/artist/15884"}}]}`)
		case "api.deezer.com":
			_, _ = fmt.Fprintf(rec, `{"id":15884,"picture_xl":%q}`, photo)
		default:
			rec.Header().Set("Content-Type", "image/jpeg")
			_, _ = rec.WriteString("\xff\xd8\xff odjb")
		}
		return rec.Result(), nil
	})}
	modes := metadata.NewModes(func(string) string { return "" })
	if err := modes.Set(metadata.ModeOwn); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	start := func() (*library.Service, string, func()) {
		lib := &library.Service{Store: db, Queue: q, Artwork: &library.ArtworkCache{Dir: dir, HTTP: client, OwnMusic: modes.Direct}, OwnArt: library.OwnMusicArt{
			Enabled: modes.Direct,
			Artists: &metadata.MusicBrainz{HTTP: client},
			Deezer:  &metadata.ArtistImages{HTTP: client, Gap: time.Millisecond},
		}}
		srv := httptest.NewServer(New(Server{Store: db, Queue: q, Library: lib, Metadata: &metadata.Static{}}).Handler())
		return lib, srv.URL + "/api/v1/music-trending/art/artist/", srv.Close
	}
	lib, u, stop := start()
	slow.Store(true)
	began := time.Now()
	res, err := http.Get(u + mbid)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if took := time.Since(began); res.StatusCode != 204 || took > time.Second {
		t.Fatalf("first ask: %d after %s, want a quick 204", res.StatusCode, took)
	}
	slow.Store(false)
	if _, err := lib.OwnMusicPicture(t.Context(), "artist", mbid); err != nil {
		t.Fatal(err)
	}
	stop()

	down.Store(true)
	_, u, stop = start()
	defer stop()
	res, err = http.Get(u + mbid)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("stored photo after restart with the network down: %d, want 200", res.StatusCode)
	}
	if err := modes.Set(metadata.ModeOff); err != nil {
		t.Fatal(err)
	}
	if _, ok := lib.StoredOwnMusicPicture(t.Context(), "artist", mbid); ok {
		t.Fatal("own-keys photo answered with lookups off")
	}
}
