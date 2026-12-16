package mediaservers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestOwnedQualities(t *testing.T) {
	plex := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		typ := r.URL.Query().Get("type")
		switch {
		case r.URL.Path == "/library/sections":
			_, _ = rw.Write([]byte(`<MediaContainer><Directory key="1" type="movie" title="Films"/><Directory key="2" type="show" title="TV"/></MediaContainer>`))
		case r.URL.Path == "/library/sections/1/all":
			_, _ = rw.Write([]byte(`<MediaContainer><Video ratingKey="11"><Guid id="tmdb://329865"/>
				<Media videoResolution="720" videoCodec="h264" audioCodec="aac"><Part file="/d/Arrival.720p.mkv"/></Media>
				<Media videoResolution="1080" videoCodec="hevc" audioCodec="eac3"><Part file="/d/Arrival.2016.1080p.WEB-DL.mkv"/></Media></Video></MediaContainer>`))
		case r.URL.Path == "/library/sections/2/all" && typ == "2":
			_, _ = rw.Write([]byte(`<MediaContainer><Directory ratingKey="22"><Guid id="tvdb://81189"/></Directory></MediaContainer>`))
		case r.URL.Path == "/library/sections/2/all" && typ == "4":
			_, _ = rw.Write([]byte(`<MediaContainer><Video ratingKey="23" grandparentRatingKey="22" parentIndex="2" index="3">
				<Media videoResolution="sd" videoCodec="mpeg4"><Part file="C:\tv\Show.S02E03.avi"/></Media></Video></MediaContainer>`))
		default:
			rw.WriteHeader(http.StatusNotFound)
		}
	})
	jelly := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/Library/VirtualFolders":
			_, _ = rw.Write([]byte(`[{"Name":"Films","CollectionType":"movies","ItemId":"1"},{"Name":"TV","CollectionType":"tvshows","ItemId":"2"}]`))
		case q.Get("IncludeItemTypes") == "Movie":
			_, _ = rw.Write([]byte(`{"Items":[{"Id":"j1","ProviderIds":{"Tmdb":"329865"},"MediaSources":[{"Path":"/d/Arrival.2016.1080p.WEB-DL.mkv",
				"MediaStreams":[{"Type":"Video","Codec":"hevc","Width":1920,"Height":800},{"Type":"Audio","Codec":"eac3"}]}]}]}`))
		case q.Get("IncludeItemTypes") == "Series":
			_, _ = rw.Write([]byte(`{"Items":[{"Id":"j2","ProviderIds":{"Tvdb":"81189"}}]}`))
		case q.Get("IncludeItemTypes") == "Episode":
			_, _ = rw.Write([]byte(`{"Items":[{"Id":"j3","SeriesId":"j2","ParentIndexNumber":2,"IndexNumber":3,"MediaSources":[{"Path":"/tv/Show.S02E03.avi",
				"MediaStreams":[{"Type":"Video","Codec":"mpeg4","Width":720,"Height":400}]}]}]}`))
		default:
			rw.WriteHeader(http.StatusNotFound)
		}
	})
	for kind, h := range map[string]http.Handler{"plex": plex, "jellyfin": jelly} {
		t.Run(kind, func(t *testing.T) {
			srv := httptest.NewServer(h)
			defer srv.Close()
			ctx := context.Background()
			w := newWorld(t)
			m, err := Add(ctx, w.s, w.v, Input{Name: "Home", Kind: kind, URL: srv.URL, Token: tok}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			if err := saveOwnedLibraries(ctx, w.s, m.ID, []string{"1", "2"}, domain.System); err != nil {
				t.Fatal(err)
			}
			l := &Linker{Store: w.s, Vault: w.v, Paused: true}
			if err := l.saveCopies(ctx, m, []string{"1", "2"}); err != nil {
				t.Fatal(err)
			}
			movie, err := mediafiles.ServerCopies(ctx, w.s.Read(), "movie", map[string]string{"tmdb": "329865"})
			if err != nil {
				t.Fatal(err)
			}
			c := movie[[2]int{}]
			if c.Words() != "1080p · HEVC · EAC3" || c.Name != "Arrival.2016.1080p.WEB-DL" {
				t.Fatalf("movie: %q %q", c.Words(), c.Name)
			}
			show, err := mediafiles.ServerCopies(ctx, w.s.Read(), "show", map[string]string{"tvdb": "81189"})
			if err != nil {
				t.Fatal(err)
			}
			if e := show[[2]int{2, 3}]; e.Resolution() != 480 || e.Name != "Show.S02E03" {
				t.Fatalf("episode: %+v", e)
			}
			// Switching the libraries off drops what was read.
			if err := saveOwnedLibraries(ctx, w.s, m.ID, nil, domain.System); err != nil {
				t.Fatal(err)
			}
			if got, _ := mediafiles.ServerCopies(ctx, w.s.Read(), "movie", map[string]string{"tmdb": "329865"}); len(got) != 0 {
				t.Fatalf("kept: %v", got)
			}
		})
	}
}

// Plex's list gives no HDR; a 4K item is read on its own for it.
func TestPlexHDRReadFor4K(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/library/sections":
			_, _ = rw.Write([]byte(`<MediaContainer><Directory key="1" type="movie" title="Films"/></MediaContainer>`))
		case "/library/sections/1/all":
			_, _ = rw.Write([]byte(`<MediaContainer><Video ratingKey="11"><Guid id="tmdb://1"/><Media videoResolution="4k" videoCodec="hevc"><Part file="/d/A.mkv"/></Media></Video>
				<Video ratingKey="12"><Guid id="tmdb://2"/><Media videoResolution="1080" videoCodec="h264"><Part file="/d/B.mkv"/></Media></Video></MediaContainer>`))
		case "/library/metadata/11":
			_, _ = rw.Write([]byte(`<MediaContainer><Video><Media><Part><Stream streamType="1" DOVIPresent="1" colorTrc="smpte2084"/><Stream streamType="2"/></Part></Media></Video></MediaContainer>`))
		default:
			t.Errorf("unexpected read %s", r.URL.Path) // the 1080p item is never read on its own
			rw.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	w := newWorld(t)
	m, err := Add(ctx, w.s, w.v, Input{Name: "Home", Kind: "plex", URL: srv.URL, Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveOwnedLibraries(ctx, w.s, m.ID, []string{"1"}, domain.System); err != nil {
		t.Fatal(err)
	}
	l := &Linker{Store: w.s, Vault: w.v, Paused: true}
	if err := l.saveCopies(ctx, m, []string{"1"}); err != nil {
		t.Fatal(err)
	}
	got, err := mediafiles.ServerCopies(ctx, w.s.Read(), "movie", map[string]string{"tmdb": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if words := got[[2]int{}].Words(); words != "2160p · DV+HDR10 · HEVC" {
		t.Fatalf("words %q", words)
	}
}
