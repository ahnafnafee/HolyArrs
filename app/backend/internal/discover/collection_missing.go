package discover

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// maxMissingAsk caps the movie series one Show missing read covers; the
// Library asks again for the series further down the page.
const maxMissingAsk = 50

// CollectionMissing is one movie series' movies the Library lacks (#1203).
type CollectionMissing struct {
	TMDBID string     `json:"tmdb_id"`
	Parts  []ItemView `json:"parts"`
	// Coming counts the missing movies with no release yet, left out of Parts.
	Coming int `json:"coming"`
	// Unread: the series could not be looked up now; ask again later.
	Unread bool `json:"unread,omitempty"`
}

// collectionMissing answers GET /api/v1/collections/missing?ids=<TMDB
// collection ids>: per series, the released movies not in the Library,
// without Never-add, hidden or (for a Kid) over-limit movies. The parts
// come from the Explore list cache (a day), through its limiter.
func (h *Handlers) collectionMissing(w http.ResponseWriter, r *http.Request) {
	var ids []string
	seen := map[string]bool{}
	for _, s := range strings.Split(r.URL.Query().Get("ids"), ",") {
		s = strings.TrimSpace(s)
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 && !seen[s] {
			seen[s] = true
			ids = append(ids, s)
		}
	}
	if len(ids) == 0 || len(ids) > maxMissingAsk {
		webserver.Fail(w, http.StatusBadRequest, "ids needs 1 to 50 TMDB collection ids, joined by commas")
		return
	}
	// Counted like every other Explore read, so one person cannot keep
	// asking without end.
	if !h.Cache.Allow(h.UserID(r), time.Now()) {
		w.Header().Set("Retry-After", "60")
		webserver.Fail(w, http.StatusTooManyRequests, "too many Explore requests; try again in a minute")
		return
	}
	src := h.LiveExplore(r.Context())
	out := make([]CollectionMissing, 0, len(ids))
	for _, id := range ids {
		m, err := h.missingOf(r.Context(), r, src, id)
		if err != nil {
			if r.Context().Err() != nil {
				return
			}
			m = CollectionMissing{TMDBID: id, Parts: []ItemView{}, Unread: true}
		}
		out = append(out, m)
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"collections": out})
}

func (h *Handlers) missingOf(ctx context.Context, r *http.Request, src engine.Source, id string) (CollectionMissing, error) {
	items, err := src.List(ctx, engine.Request{List: "collection", Kind: "movie", Ref: id})
	if err != nil {
		return CollectionMissing{}, err
	}
	return h.missingFrom(ctx, h.KidMax(r), h.UserID(r), id, items, time.Now())
}

// missingFrom keeps the released movies the Library lacks; an unreleased
// one is only counted. Never-add, hidden and over-limit movies drop out.
func (h *Handlers) missingFrom(ctx context.Context, view metadata.View, me int64, id string, items []engine.Item, now time.Time) (CollectionMissing, error) {
	out := CollectionMissing{TMDBID: id, Parts: []ItemView{}}
	today := now.Format("2006-01-02")
	var released []metadata.DiscoverItem
	for _, it := range items {
		if it.Kind != "movie" || it.TMDBID == "" {
			continue
		}
		d := metadata.DiscoverItem{TMDBID: it.TMDBID, Kind: "movie", Name: it.Name, Year: it.Year, Poster: it.Poster, Backdrop: it.Backdrop, Overview: it.Overview, Genres: it.Genres, Released: it.Released}
		if it.Released == "" || it.Released > today {
			out.Coming++
			continue
		}
		released = append(released, d)
	}
	if view.Limited() {
		released = h.KidItems(ctx, view, released, 0)
	}
	views, err := h.JoinItems(ctx, released, me, len(released))
	if err != nil {
		return out, err
	}
	for _, v := range views {
		if !v.InLibrary {
			out.Parts = append(out.Parts, v)
		}
	}
	// Coming movies already in the Library (added ahead) are not missing.
	if out.Coming > 0 {
		var ahead []metadata.DiscoverItem
		for _, it := range items {
			if it.Kind == "movie" && (it.Released == "" || it.Released > today) {
				ahead = append(ahead, metadata.DiscoverItem{TMDBID: it.TMDBID, Kind: "movie"})
			}
		}
		if vs, err := h.JoinItems(ctx, ahead, me, len(ahead)); err == nil {
			out.Coming = 0
			for _, v := range vs {
				if !v.InLibrary {
					out.Coming++
				}
			}
		}
	}
	return out, nil
}
