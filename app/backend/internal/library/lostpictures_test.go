package library

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// TestLostPictureWhoCanBringItBack: which lost pictures have a source to ask,
// and that asking changes nothing saved: a plugin's poster on an artist
// shows the server's photo until the plugin sends it again.
func TestLostPictureWhoCanBringItBack(t *testing.T) {
	ctx := context.Background()
	name := func(k string) string { return ArtworkName("https://old.test/img/" + k + ".webp") }
	for _, tc := range []struct {
		name, ask  string
		own, noSrv bool
		known      bool
	}{
		{name: "a plugin's poster on an artist", ask: name("artist"), known: true},
		{name: "background", ask: name("wide"), known: true},
		{name: "own keys: no source has backgrounds", ask: name("wide"), own: true},
		{name: "no metadata server", ask: name("artist"), noSrv: true},
		{name: "too short to be a cache name", ask: "x"},
		{name: "wildcards are not matched", ask: `%_%_%_%_%_%_%_%_%_%_%_%_%_%_%_%_%_%_%`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, s, _, _ := musicService(t)
			id := addBareArtist(t, svc)
			w := newPictureWorld(t)
			w.photo, w.wide = true, true
			withPictureWorld(t, svc, w)
			if tc.noSrv {
				svc.ImageServer = ""
			}
			svc.OwnArt = OwnMusicArt{Enabled: func() bool { return tc.own }}
			art := `["poster:` + name("artist") + `"]`
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE titles SET artwork = ?, backdrop = ? WHERE id = ?", art, artworkLink+name("wide"), id)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			have, fetch := svc.LostPicture(ctx, tc.ask)
			if (fetch != nil) != tc.known || have != "" {
				t.Fatalf("have %q, known %v", have, fetch != nil)
			}
			if fetch != nil && fetch(ctx) == "" {
				t.Error("not fetched")
			}
			if ti := titleOf(t, s, id); ti.Artwork[0] != "poster:"+name("artist") || ti.Backdrop != artworkLink+name("wide") {
				t.Errorf("saved names changed: %v %q", ti.Artwork, ti.Backdrop)
			}
		})
	}
}

type deezerID int64

func (d deezerID) ArtistIDs(context.Context, string) (metadata.ArtistIDs, error) {
	return metadata.ArtistIDs{Deezer: int64(d)}, nil
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestLostPictureOwnKeys: with your own keys a lost photo comes back from
// Deezer, and is then on disk under Deezer's name with nothing more to fetch.
func TestLostPictureOwnKeys(t *testing.T) {
	ctx := context.Background()
	svc, s, _, _ := musicService(t)
	id := addBareArtist(t, svc)
	photo := metadata.DeezerImages + "/images/artist/lab.jpg"
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		if r.URL.Host == "api.deezer.com" {
			fmt.Fprintf(rec, `{"id":7,"picture_xl":%q}`, photo)
		} else {
			rec.Header().Set("Content-Type", "image/jpeg")
			_, _ = rec.WriteString("\xff\xd8\xff\xe0 a photo")
		}
		return rec.Result(), nil
	})}
	on := func() bool { return true }
	svc.Artwork = &ArtworkCache{Dir: filepath.Join(t.TempDir(), "art"), HTTP: client, OwnMusic: on}
	svc.OwnArt = OwnMusicArt{Enabled: on, Artists: deezerID(7), Deezer: &metadata.ArtistImages{HTTP: client, Gap: time.Millisecond}}
	old := ArtworkName("https://old.test/img/artist.webp")
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET artwork = ? WHERE id = ?", `["poster:`+old+`"]`, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	have, fetch := svc.LostPicture(ctx, old)
	if have != "" || fetch == nil {
		t.Fatalf("before: have %q, known %v", have, fetch != nil)
	}
	if got := fetch(ctx); got != ArtworkName(photo) || svc.Artwork.lost("poster:"+got) {
		t.Fatalf("fetched %q", got)
	}
	if have, _ = svc.LostPicture(ctx, old); have != ArtworkName(photo) {
		t.Errorf("after: have %q", have)
	}
}
