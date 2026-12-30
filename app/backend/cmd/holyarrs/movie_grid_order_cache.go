package main

import (
	"net/url"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

type movieRevisionKey struct{}

// movieOrder is one viewer's ordered, filtered Movies result. Scrolling,
// letter jumps and Back reuse it, so only the first page pays for reading and
// sorting every movie.
type movieOrder struct {
	entries   []movieEntry
	view      string
	letters   map[string]int64
	kindTotal int
	matched   int
}

type movieFacetData struct {
	counts    movieFacetCounts
	askers    []gridPerson
	missing   int
	better    int
	kindTotal int
	matched   int
}

type movieStatusTotals struct {
	allMissing int
	allBetter  int
	byFolder   map[int64][2]int
}

func (s *movieStatusTotals) forFolder(folder int64) (int, int) {
	if folder > 0 {
		pair := s.byFolder[folder]
		return pair[0], pair[1]
	}
	return s.allMissing, s.allBetter
}

// A few recent orders, each for at most a minute and only for the database
// revision it was read at.
type movieCache[T any] struct {
	mu   sync.Mutex
	kept map[string]movieCacheEntry[T]
}
type movieCacheEntry[T any] struct {
	val *T
	at  time.Time
}

const movieOrdersKept, movieOrderLife = 8, time.Minute

var (
	movieOrderCache  = &movieCache[movieOrder]{kept: map[string]movieCacheEntry[movieOrder]{}}
	movieFacetCache  = &movieCache[movieFacetData]{kept: map[string]movieCacheEntry[movieFacetData]{}}
	movieStatusCache = &movieCache[movieStatusTotals]{kept: map[string]movieCacheEntry[movieStatusTotals]{}}
)

func (c *movieCache[T]) get(key string) *T {
	if key == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.kept[key]
	if !ok || time.Since(e.at) > movieOrderLife {
		delete(c.kept, key)
		return nil
	}
	return e.val
}

func (c *movieCache[T]) put(key string, val *T) {
	if key == "" || val == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for k, e := range c.kept {
		if now.Sub(e.at) > movieOrderLife {
			delete(c.kept, k)
		}
	}
	if len(c.kept) >= movieOrdersKept {
		var oldest string
		for k, e := range c.kept {
			if oldest == "" || e.at.Before(c.kept[oldest].at) {
				oldest = k
			}
		}
		delete(c.kept, oldest)
	}
	c.kept[key] = movieCacheEntry[T]{val, now}
}

// movieOrderKey is empty when the order must not be kept: no stable revision
// for this snapshot. Page position parameters are left out of the key.
func movieOrderKey(rev, viewer string, q url.Values) string {
	if rev == "" {
		return ""
	}
	order := url.Values{}
	for k, v := range q {
		switch k {
		case "offset", "limit", "view", "locate", "letter", "mode":
		default:
			order[k] = v
		}
	}
	return webserver.TagFor("movie-order", rev, viewer, order.Encode())
}

func movieFacetKey(rev, viewer string, q url.Values) string {
	if rev == "" {
		return ""
	}
	facets := url.Values{}
	for k, v := range q {
		switch k {
		case "sort", "dir", "group", "missing", "complete", "offset", "limit", "view", "locate", "letter", "mode":
		default:
			facets[k] = v
		}
	}
	return webserver.TagFor("movie-facets", rev, viewer, facets.Encode())
}

func movieStatusKey(rev, viewer string) string {
	if rev == "" {
		return ""
	}
	return webserver.TagFor("movie-status", rev, viewer)
}
