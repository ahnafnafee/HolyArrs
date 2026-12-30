package discover

import (
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// LibraryArtwork serves a stored Library picture by its cache name (no
// cache: not found). One the cache dropped is fetched again (within the
// person's miss budget).
func LibraryArtwork(w http.ResponseWriter, r *http.Request, lib *library.Service, misses *ArtworkBudget) {
	c := lib.Artwork
	if c == nil {
		http.NotFound(w, r)
		return
	}
	name, p, ok := StoredPicture(w, r, lib, misses, r.PathValue("name"))
	if !ok {
		return
	}
	// ?size=250: the small copy for thumbnails (made here once, like album covers).
	if r.URL.Query().Get("size") == "250" {
		if n, sp, err := c.Smaller(name, 250); err == nil && n != name {
			// A day, not a year: the address stays when the stored picture is replaced.
			library.ServeArtworkCached(w, r, n, sp, "private, max-age=86400")
			return
		}
	}
	library.ServeArtwork(w, r, name, p)
}

// StoredPicture finds a stored Library picture's file by its cache name. One
// the cache dropped is fetched again (within the person's miss budget); its
// name may then be another. When ok is false the answer is already sent.
func StoredPicture(w http.ResponseWriter, r *http.Request, lib *library.Service, misses *ArtworkBudget, name string) (now, path string, ok bool) {
	c := lib.Artwork
	if path, ok = c.Path(name); ok {
		return name, path, true
	}
	now, fetch := lib.LostPicture(r.Context(), name)
	if now == "" && fetch != nil {
		if !misses.MissOK(w, r) {
			return "", "", false
		}
		now = fetch(r.Context())
	}
	if path, ok = c.Path(now); !ok {
		http.NotFound(w, r)
	}
	return now, path, ok
}

// TMDBArtwork serves a TMDB picture (search results, Explore rows, title
// pages) through the artwork cache: fetched once at TMDB's own size (with
// no Referer, through the metadata server's pass-through when TMDB cannot
// be reached), kept on disk at most six months, then sent from here, so
// the browser never calls TMDB itself.
func TMDBArtwork(w http.ResponseWriter, r *http.Request, c *library.ArtworkCache, misses *ArtworkBudget) {
	if c == nil {
		http.NotFound(w, r)
		return
	}
	src, ok := library.TMDBArtworkURL(metadata.ImageBase, r.PathValue("size"), r.PathValue("file"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	ServeRemoteArtwork(w, r, c, misses, src, library.ServeArtwork)
}

// TVDBArtwork serves a TheTVDB picture (show search and import matches
// when TheTVDB gives show details) through the artwork cache, like
// TMDBArtwork, so the browser never calls TheTVDB itself (#1488).
func TVDBArtwork(w http.ResponseWriter, r *http.Request, c *library.ArtworkCache, misses *ArtworkBudget) {
	src, ok := library.TVDBArtworkURL(r.URL.Query().Get("p"))
	if c == nil || !ok {
		http.NotFound(w, r)
		return
	}
	ServeRemoteArtwork(w, r, c, misses, src, library.ServeArtwork)
}

// ServeRemoteArtwork sends the picture at src from the artwork cache with
// send, fetching it once on a miss (within the person's miss budget).
func ServeRemoteArtwork(w http.ResponseWriter, r *http.Request, c *library.ArtworkCache, misses *ArtworkBudget, src string, send func(http.ResponseWriter, *http.Request, string, string)) {
	name := library.ArtworkName(src)
	p, ok := c.Path(name)
	if ok {
		c.Recheck(src, nil) // a copy past TMDB's six months is fetched again
	} else {
		if !misses.MissOK(w, r) {
			return
		}
		if _, err := c.Fetch(r.Context(), src); err != nil {
			http.Error(w, "picture unavailable", http.StatusBadGateway)
			return
		}
		if p, ok = c.Path(name); !ok {
			http.NotFound(w, r)
			return
		}
	}
	send(w, r, name, p)
}
