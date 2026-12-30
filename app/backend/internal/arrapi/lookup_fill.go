package arrapi

import (
	"cmp"
	"context"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A search by name finds a show's name and little else, while Sonarr's
// answers carry the TVDB id and the seasons, and apps like Doplarr ask for
// a season straight from them. So a lookup by name reads each new result's
// details too.

const (
	lookupFresh  = 24 * time.Hour   // how long a kept answer spares the source
	lookupWait   = 15 * time.Second // an app waiting on a lookup gets what has come
	lookupAtOnce = 8
	lookupMost   = 20 // results that may ask the source: one page
	// TheTVDB answers 50 results, and all installs share the metadata
	// server's small hourly allowance for it.
	lookupMostTVDB = 10
)

// showSummarizer is a source that can give a show's ids and seasons in one
// request, without all of its details.
type showSummarizer interface {
	ShowSummary(ctx context.Context, id string) (metadata.Show, error)
}

// fillShows completes the search results at these places in list, best match
// first, so when time runs out only the last ones miss their details. A
// result whose details cannot be read stays as the search gave it.
func (h *handler) fillShows(ctx context.Context, list []metadata.Show, places []int) {
	ctx, cancel := context.WithTimeout(ctx, lookupWait)
	defer cancel()
	details := make([]*metadata.Show, len(places))
	var ask []int
	for n, i := range places {
		sh := &list[i]
		if sh.IDs[sh.Source] == "" || len(sh.Seasons) > 0 || len(sh.Episodes) > 0 {
			continue
		}
		kept, have := metadata.LoadKept[metadata.Show](ctx, h.Store, lookupKey(sh))
		if have {
			details[n] = &kept.V // an old one stands until the source answers
		}
		most := lookupMost
		if sh.Source == "tvdb" {
			most = lookupMostTVDB
		}
		if n < most && (!have || time.Since(kept.At) >= lookupFresh) {
			ask = append(ask, n)
		}
	}
	var wg sync.WaitGroup
	turns := make(chan struct{}, lookupAtOnce)
	for _, n := range ask {
		select {
		case turns <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-turns }()
			if full, ok := h.showDetails(ctx, &list[places[n]]); ok {
				details[n] = &full
			}
		})
	}
	wg.Wait()
	for n, full := range details {
		if full != nil {
			mergeShow(&list[places[n]], *full)
		}
	}
}

func lookupKey(sh *metadata.Show) string {
	return "arrseries|" + sh.Source + ":" + sh.IDs[sh.Source]
}

// showDetails asks the source for one result's details and keeps them, so
// that the same search does not ask again.
func (h *handler) showDetails(ctx context.Context, sh *metadata.Show) (metadata.Show, bool) {
	p, err := h.Library.Shows.Get(sh.Source)
	if err != nil {
		return metadata.Show{}, false
	}
	var full metadata.Show
	id := sh.Source + ":" + sh.IDs[sh.Source]
	if s, ok := p.(showSummarizer); ok {
		full, err = s.ShowSummary(ctx, id)
	} else {
		full, err = p.Show(ctx, id)
	}
	if err != nil {
		return metadata.Show{}, false
	}
	// Only what a lookup answers is kept: the seasons, not every episode.
	full.Episodes, full.People, full.OtherNames = nil, nil, nil
	metadata.KeepOnDisk(ctx, h.Store, lookupKey(sh), full)
	return full, true
}

// mergeShow adds what the search left out. TheTVDB's search names a show in
// its original language; where the details bring the English name, the one
// the add uses, that wins.
func mergeShow(sh *metadata.Show, full metadata.Show) {
	if sh.Source == "tvdb" {
		sh.Name, sh.Overview = cmp.Or(full.Name, sh.Name), cmp.Or(full.Overview, sh.Overview)
	}
	for k, v := range full.IDs {
		sh.IDs[k] = cmp.Or(sh.IDs[k], v)
	}
	sh.Seasons, sh.Status = full.Seasons, cmp.Or(full.Status, sh.Status)
	sh.Year, sh.Runtime = cmp.Or(sh.Year, full.Year), cmp.Or(sh.Runtime, full.Runtime)
	sh.Overview, sh.Rating = cmp.Or(sh.Overview, full.Overview), cmp.Or(sh.Rating, full.Rating)
	sh.Network, sh.AirTime = cmp.Or(sh.Network, full.Network), cmp.Or(sh.AirTime, full.AirTime)
	sh.Poster, sh.Backdrop = cmp.Or(sh.Poster, full.Poster), cmp.Or(sh.Backdrop, full.Backdrop)
	sh.Votes, sh.Score = cmp.Or(sh.Votes, full.Votes), cmp.Or(sh.Score, full.Score)
	if len(sh.Genres) == 0 {
		sh.Genres = full.Genres
	}
}
