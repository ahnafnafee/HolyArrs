package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// showSources are the show details sources: TMDB (with anime release
// numbers) and TVmaze through the metadata server, or asked directly in
// Your own keys mode, and TheTVDB with the owner's own key and PIN.
// HOLYARRS_TVMAZE_URL points at a stand-in (tests); a
// TVmaze stand-in is asked directly, and HOLYARRS_DIRECT_SOURCES=1
// (developers only) keeps the real TVmaze behind the server for TVDB and
// IMDb ids.
func showSources(v *secrets.Vault, hosted *metadata.Hosted) metadata.ShowSources {
	var maze metadata.ShowProvider = &metadata.TVMaze{BaseURL: os.Getenv("HOLYARRS_TVMAZE_URL")}
	if !standIn("HOLYARRS_TVMAZE_URL") {
		var direct metadata.ShowProvider
		if directSources() {
			direct = maze
		}
		// Your own keys asks TVmaze itself, read with the server's checks.
		maze = metadata.ModeShows{Modes: hosted.Modes, Server: hosted.Service.Shows("tvmaze", direct),
			Direct: metadata.GuardedTVMaze{TVMaze: &metadata.TVMaze{HTTP: hosted.Direct}}}
	}
	tmdb := hosted.Service.AnimeShows(hosted.TMDB())
	return metadata.ShowSources{
		"tmdb":   tmdb,
		"tvmaze": maze,
		"tvdb":   metadata.TVDBOrTMDB{TVDB: tvdbSource(v, hosted), Hosted: metadata.HostedTVDB{Service: hosted.Service}, TMDB: tmdb},
	}
}

// directSources reports HOLYARRS_DIRECT_SOURCES=1: a developer stand-in
// that lets this install ask Deezer, Wikipedia, MusicBrainz and TVmaze
// itself. Off by default and never for installs: they ask the metadata
// server only.
func directSources() bool { return os.Getenv("HOLYARRS_DIRECT_SOURCES") == "1" }

// standIn reports a stand-in address (tests) named by the variable.
func standIn(name string) bool {
	v := strings.TrimSpace(os.Getenv(name))
	return v != "" && v != "off"
}

// artistImages is the direct Deezer and Wikipedia client, a stand-in
// only: HOLYARRS_DEEZER_URL names a stand-in (tests), and
// HOLYARRS_DIRECT_SOURCES=1 (developers) reaches the real Deezer over
// public addresses. Off otherwise ("off", or nothing named): the metadata
// server answers instead.
func artistImages() *metadata.ArtistImages {
	env := strings.TrimRight(os.Getenv("HOLYARRS_DEEZER_URL"), "/")
	switch {
	case env == "off", env == "" && (os.Getenv("HOLYARRS_MUSICBRAINZ_URL") != "" || !directSources()):
		return nil
	case env != "":
		return &metadata.ArtistImages{BaseURL: env}
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil // the policy must see the real address
	t.DialContext = outbound.PolicyDialer(outbound.PublicOnly).DialContext
	return &metadata.ArtistImages{BaseURL: metadata.DeezerBase, HTTP: &http.Client{Transport: t}}
}

var pauseIgnored sync.Once

// musicBrainzPause is the pause between requests to a person's own
// MusicBrainz server. It is 0 (the usual second) when none is set, and
// when it cannot be used; ignored then says why. musicbrainz.org allows
// one request a second, so no pause ever counts for it, nor for a blank
// address, which means musicbrainz.org.
func musicBrainzPause(address, interval string) (pause time.Duration, ignored string) {
	interval = strings.TrimSpace(interval)
	if interval == "" {
		return 0, ""
	}
	if metadata.OnPublicMusicBrainz(address) {
		return 0, "it needs HOLYARRS_MUSICBRAINZ_URL with the address of your own MusicBrainz server"
	}
	d, err := time.ParseDuration(interval)
	if err != nil || d <= 0 {
		return 0, "it must be a time above zero with its unit, such as 100ms"
	}
	return d, ""
}

// musicSource is MusicBrainz at no more than one request a second (one
// shared limiter), with answers kept in the lookup_cache table. The base
// URL and cache hours are settings (Settings > Music), read on each
// request; HOLYARRS_MUSICBRAINZ_URL points at a stand-in (tests) and wins.
// Its own clients reach public addresses only, or the local network too
// (never cloud metadata addresses) when the music settings allow it or
// the stand-in is used. HOLYARRS_MUSICBRAINZ_INTERVAL sets the spacing
// only when HOLYARRS_MUSICBRAINZ_URL names a server of the person's own.
func musicSource(s *database.Store, version string) *metadata.MusicBrainz {
	env := os.Getenv("HOLYARRS_MUSICBRAINZ_URL")
	var limiter *metadata.Limiter
	pause, ignored := musicBrainzPause(env, os.Getenv("HOLYARRS_MUSICBRAINZ_INTERVAL"))
	if pause > 0 {
		limiter = &metadata.Limiter{Every: pause}
	}
	if ignored != "" {
		// musicSource runs twice at the start; one line is enough.
		pauseIgnored.Do(func() { log.Print("HOLYARRS_MUSICBRAINZ_INTERVAL is ignored, the pause stays at 1 second: " + ignored) })
	}
	client := func(allow func(net.IP) bool) *http.Client {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.Proxy = nil // the policy must see the real address
		t.DialContext = outbound.BuiltinDialer(allow)
		return &http.Client{Transport: t}
	}
	public, local := client(outbound.PublicOnly), client(outbound.NotMetadata)
	return &metadata.MusicBrainz{
		Client: func(ctx context.Context) *http.Client {
			if env != "" {
				return local
			}
			if d, _ := library.ReadMusicDefaults(ctx, s.Read()); d.AllowLocal {
				return local
			}
			return public
		},
		BaseURL: func(ctx context.Context) string {
			if env != "" {
				return env
			}
			d, _ := library.ReadMusicDefaults(ctx, s.Read())
			return d.MusicBrainzURL
		},
		TTL: func(ctx context.Context) time.Duration {
			d, _ := library.ReadMusicDefaults(ctx, s.Read())
			return time.Duration(d.CacheHours) * time.Hour
		},
		UserAgent: metadata.UserAgentFor(version),
		Limiter:   limiter,
		Cache:     metadata.LookupCache{Store: s},
	}
}
