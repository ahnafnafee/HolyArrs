package music

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

type ownArtTransport func(*http.Request) (*http.Response, error)

func (f ownArtTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOwnKeysMusicArtwork(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	q := jobs.New(db, jobs.Options{})

	const (
		deezerPhoto     = metadata.DeezerImages + "/images/artist/example.jpg"
		albumCover      = metadata.CoverArtArchive + "/release-group/" + apiAlbum + "/front-500"
		missingCover    = metadata.CoverArtArchive + "/release-group/" + apiLive + "/front-500"
		archiveDownload = "https://archive.org/download/mbid-example/front.jpg"
		archiveJPEG     = "https://dn710801.ca.archive.org/0/items/cover/front.jpg"
		photoBytes      = "\xff\xd8\xff artist"
		coverBytes      = "\xff\xd8\xff album"
	)
	var missingRequests atomic.Int32
	client := &http.Client{Transport: ownArtTransport(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		switch r.URL.String() {
		case "https://musicbrainz.org/ws/2/artist/" + apiArtist + "?fmt=json&inc=url-rels":
			rec.Header().Set("Content-Type", "application/json")
			_, _ = rec.WriteString(`{"relations":[{"url":{"resource":"https://www.deezer.com/artist/15884"}}]}`)
		case metadata.DeezerBase + "/artist/15884":
			rec.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(rec, `{"id":15884,"picture_big":%q}`, deezerPhoto)
		case deezerPhoto, archiveJPEG:
			rec.Header().Set("Content-Type", "image/jpeg")
			body := photoBytes
			if r.URL.String() == archiveJPEG {
				body = coverBytes
			}
			_, _ = rec.WriteString(body)
		case missingCover:
			missingRequests.Add(1)
			rec.WriteHeader(http.StatusNotFound)
		case albumCover:
			rec.Header().Set("Location", archiveDownload)
			rec.WriteHeader(http.StatusTemporaryRedirect)
		case archiveDownload:
			rec.Header().Set("Location", archiveJPEG)
			rec.WriteHeader(http.StatusFound)
		default:
			t.Errorf("unexpected outgoing request %s", r.URL)
			rec.WriteHeader(http.StatusNotFound)
		}
		return rec.Result(), nil
	})}
	modes := metadata.NewModes(func(string) string { return "" })
	if err := modes.Set(metadata.ModeOwn); err != nil {
		t.Fatal(err)
	}
	cache := &library.ArtworkCache{Dir: t.TempDir(), HTTP: client, OwnMusic: modes.Direct}
	lib := &library.Service{Store: db, Queue: q, Artists: apiMusic(), Artwork: cache, OwnArt: library.OwnMusicArt{
		Enabled: modes.Direct,
		Artists: &metadata.MusicBrainz{HTTP: client, Cache: metadata.LookupCache{Store: db}},
		Deezer:  &metadata.ArtistImages{HTTP: client, Gap: time.Millisecond},
	}}
	srv := httptest.NewServer(New(Server{Store: db, Queue: q, Library: lib, Metadata: &metadata.Static{}}).Handler())
	defer srv.Close()
	u := srv.URL + "/api/v1"
	do(t, "POST", u+"/library-folders", fmt.Sprintf(`{"path":%q,"kind":"music","label":"Music"}`, t.TempDir()), 201)
	var added struct {
		Title mediafiles.Title `json:"title"`
	}
	if err := json.Unmarshal(do(t, "POST", u+"/artists", `{"id":"mbid:`+apiArtist+`","albums":"all"}`, 201), &added); err != nil {
		t.Fatal(err)
	}

	// The first ask is answered at once (204, fetched behind it); the photo answers once stored.
	artistURL := u + "/music-trending/art/artist/" + apiArtist
	var body []byte
	for i := 0; i < 100; i++ {
		res, err := http.Get(artistURL)
		if err != nil {
			t.Fatal(err)
		}
		body, _ = io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode == 200 {
			break
		}
		if res.StatusCode != 204 || res.Header.Get("Retry-After") == "" {
			t.Fatalf("artist photo before it is stored: %d, Retry-After %q", res.StatusCode, res.Header.Get("Retry-After"))
		}
		time.Sleep(50 * time.Millisecond)
	}
	if string(body) != photoBytes {
		t.Fatalf("artist photo body %q", body)
	}
	if _, err := lib.RefreshArtist(ctx, added.Title.ID, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	var title mediafiles.Title
	if err := database.Get(ctx, db.Read(), "titles", added.Title.ID, &title); err != nil {
		t.Fatal(err)
	}
	if len(title.Artwork) != 1 || title.Artwork[0] != "poster:"+library.ArtworkName(deezerPhoto) {
		t.Fatalf("Library artist artwork %v", title.Artwork)
	}

	albums, err := library.Albums(ctx, db.Read(), title.ID)
	if err != nil {
		t.Fatal(err)
	}
	albumIDs := make(map[string]int64, len(albums))
	for _, a := range albums {
		albumIDs[a.MBID] = a.ID
	}
	if albumIDs[apiAlbum] == 0 || albumIDs[apiLive] == 0 {
		t.Fatalf("want two known albums, got %v", albums)
	}
	if body := do(t, "GET", fmt.Sprintf("%s/albums/%d/cover", u, albumIDs[apiAlbum]), "", 200); string(body) != coverBytes {
		t.Fatalf("album cover body %q", body)
	}
	if _, ok := cache.Path(library.ArtworkName(albumCover)); !ok {
		t.Fatal("album cover was not cached")
	}
	path := fmt.Sprintf("%s/albums/%d/cover", u, albumIDs[apiLive])
	do(t, "GET", path, "", 204)
	do(t, "GET", path, "", 204)
	if got := missingRequests.Load(); got != 1 {
		t.Fatalf("Cover Art Archive received %d requests for a missing cover, want 1", got)
	}
	if err := modes.Set(metadata.ModeOff); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Fetch(ctx, albumCover); !errors.Is(err, library.ErrArtworkURL) {
		t.Fatalf("direct artwork allowed with lookups off: %v", err)
	}
}
