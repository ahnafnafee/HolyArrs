package shows

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// tmdbFinder finds a show's tmdb id and wide picture from its tvdb or
// imdb id.
type tmdbFinder interface {
	ShowTMDBMatch(ctx context.Context, id string) (tmdbID, backdrop string, err error)
}

// fillTMDBIDs gives results from another details source (TVMaze) their
// tmdb id when TMDB knows the show, so search can offer Add and the
// details page, and TMDB's wide picture when they have none, so the card
// is not a cut poster. Misses are left as they are.
func fillTMDBIDs(ctx context.Context, f tmdbFinder, list []metadata.Show) {
	if f == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	var mu sync.Mutex
	sem := make(chan struct{}, 4)
	for i := range list {
		ids := list[i].IDs
		if ids == nil || (ids["tmdb"] != "" && list[i].Backdrop != "") {
			continue
		}
		var try []string
		if v := ids["tvdb"]; v != "" {
			try = append(try, "tvdb:"+v)
		}
		if v := ids["imdb"]; v != "" {
			try = append(try, "imdb:"+v)
		}
		if len(try) == 0 {
			continue
		}
		wg.Add(1)
		go func(i int, try []string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			for _, id := range try {
				if v, back, err := f.ShowTMDBMatch(ctx, id); err == nil && v != "" {
					mu.Lock()
					defer mu.Unlock()
					// A TMDB id the show already has is kept; the wide
					// picture is taken only from that same show.
					if had := list[i].IDs["tmdb"]; had != "" && had != v {
						return
					}
					list[i].IDs["tmdb"] = v
					if list[i].Backdrop == "" {
						list[i].Backdrop = back
					}
					return
				}
			}
		}(i, try)
	}
	wg.Wait()
}

// copiedTMDB says a show's TMDB id is its own TVDB or TVmaze id: a number
// copied into the wrong field, which on TMDB names another show.
func copiedTMDB(ids map[string]string) bool {
	v := ids["tmdb"]
	return v != "" && (v == ids["tvdb"] || v == ids["tvmaze"])
}

// fillFromTMDB gives a show from TVmaze or TVDB its TMDB id and TMDB's
// wide picture when it has none, before it is stored on add or refresh,
// so library cards show the wide art and not a cut poster (#1174).
// A show whose copied TMDB id was just refused (fixCopiedTMDB found no
// same show) is left without one: TMDB's find named another show.
func (s *Service) fillFromTMDB(ctx context.Context, sh *metadata.Show, refused bool) {
	if sh.Source == "tmdb" || (refused && sh.IDs["tmdb"] == "") {
		return
	}
	p, err := s.showSource("tmdb")
	if err != nil {
		return
	}
	f, ok := p.(tmdbFinder)
	if !ok {
		return
	}
	list := []metadata.Show{*sh}
	fillTMDBIDs(ctx, f, list)
	*sh = list[0]
}

// fixCopiedTMDB drops such an id from an answer of another source and
// looks the show's real TMDB id up on TMDB by its TVDB or IMDb id. TMDB's
// own answers are left as they are.
func (s *Service) fixCopiedTMDB(ctx context.Context, sh *metadata.Show) {
	if sh.Source == "tmdb" || !copiedTMDB(sh.IDs) {
		return
	}
	delete(sh.IDs, "tmdb")
	p, err := s.showSource("tmdb")
	if err != nil {
		return
	}
	for _, k := range []string{"tvdb", "imdb"} {
		if v := sh.IDs[k]; v != "" {
			if m, err := p.Show(ctx, k+":"+v); err == nil && m.IDs["tmdb"] != "" && !copiedTMDB(m.IDs) && metadata.SameShow(*sh, m) {
				sh.IDs["tmdb"] = m.IDs["tmdb"]
				return
			}
		}
	}
}

// errCopiedUnsure says no answer could be trusted for a show stored with a
// TMDB id equal to its TVDB or TVmaze id; a refresh keeps the show as it is.
var errCopiedUnsure = errors.New("TMDB gives no show that can be trusted for this one's ids; kept as it is")

// lookupKnown is lookupShow for a show already stored. A stored TMDB id
// that is a copied TVDB or TVmaze id is not used, and a TMDB answer whose
// TVDB id is not the stored one (the stored TMDB id is another show's) is
// replaced by the show found by its other ids, so a wrong TMDB id never
// turns the show into another one.
func (s *Service) lookupKnown(ctx context.Context, p metadata.ShowProvider, source, name string, ids map[string]string) (metadata.Show, error) {
	others := map[string]string{}
	for k, v := range ids {
		if k != "tmdb" {
			others[k] = v
		}
	}
	if copiedTMDB(ids) {
		sh, err := lookupShow(ctx, p, source, others)
		if !errors.Is(err, metadata.ErrShowNotFound) || source != "tmdb" {
			return sh, err
		}
		// No other id finds it: a stored TMDB id that answers with the
		// show's own name is real after all; otherwise the show is kept
		// as it is, never flagged as gone.
		if sh, err := p.Show(ctx, "tmdb:"+ids["tmdb"]); err == nil && library.NameScore(name, 0, sh.Name, 0) >= library.MatchUnsure {
			return sh, nil
		}
		return metadata.Show{}, errCopiedUnsure
	}
	sh, err := lookupShow(ctx, p, source, ids)
	if err == nil && sh.Source == "tmdb" && ids["tmdb"] != "" && ids["tvdb"] != "" && sh.IDs["tvdb"] != "" && sh.IDs["tvdb"] != ids["tvdb"] {
		if alt, err := lookupShow(ctx, p, source, others); err == nil && alt.IDs["tmdb"] != "" {
			return alt, nil
		}
	}
	return sh, err
}

// finderFor is the TMDB source when the lookup used another one.
func (h *AddHandlers) finderFor(source string) tmdbFinder {
	if source == "tmdb" || h.Lib == nil || h.Lib.Shows == nil {
		return nil
	}
	p, err := h.Lib.Shows.Get("tmdb")
	if err != nil {
		return nil
	}
	f, _ := p.(tmdbFinder)
	return f
}
