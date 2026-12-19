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

// A few recent orders, each for at most a minute and only for the database
// revision it was read at.
type movieOrders struct {
	mu   sync.Mutex
	kept map[string]movieOrderEntry
}
type movieOrderEntry struct {
	order *movieOrder
	at    time.Time
}

const movieOrdersKept, movieOrderLife = 8, time.Minute

var movieOrderCache = &movieOrders{kept: map[string]movieOrderEntry{}}

func (c *movieOrders) get(key string) *movieOrder {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.kept[key]
	if !ok || time.Since(e.at) > movieOrderLife {
		delete(c.kept, key)
		return nil
	}
	return e.order
}

func (c *movieOrders) put(key string, o *movieOrder) {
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
	c.kept[key] = movieOrderEntry{o, now}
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
