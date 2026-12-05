package metadata

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Fallback sends TMDB reads to TMDB itself with the owner's saved TMDB key
// while the metadata server is not answering, and back through the server
// once it answers again. With no key saved it does nothing: the server's
// error stands. Only TMDB reads fall back; music, charts and anime maps
// come from the server alone.
type Fallback struct {
	// Key reads the owner's saved TMDB key ("" when none).
	Key func(ctx context.Context) (string, error)
	// Base is TMDB's address; empty for TMDB itself (a stand-in in tests).
	Base string
	// HTTP reaches TMDB.
	HTTP *http.Client
	// Hold is how long the server counts as down after it failed, so reads
	// do not each wait on it first; default fallbackHold.
	Hold time.Duration

	mu    sync.Mutex
	until time.Time
	using bool
}

// fallbackHold is how long reads go to TMDB itself before the server is
// asked again.
const fallbackHold = time.Minute

// serverDown says err means the metadata server did not answer: a 5xx, a
// timeout, no connection, or a call held back after such failures. Being
// asked to wait is the server answering, not down.
func serverDown(ctx context.Context, err error) bool {
	return ctx.Err() == nil && errors.Is(err, ErrServiceUnavailable)
}

// route is the route to TMDB itself; false when no key is saved.
func (f *Fallback) route(ctx context.Context) (TMDBRoute, bool) {
	if f == nil || f.Key == nil {
		return TMDBRoute{}, false
	}
	key, err := f.Key(ctx)
	if key = strings.TrimSpace(key); err != nil || key == "" {
		return TMDBRoute{}, false
	}
	access := func(context.Context) (string, error) { return key, nil }
	return TMDBRoute{Base: f.Base, Access: access, HTTP: f.HTTP, Direct: true}, true
}

// Ready says a TMDB key is saved, so TMDB reads go on while the server is down.
func (f *Fallback) Ready(ctx context.Context) bool {
	_, ok := f.route(ctx)
	return ok
}

// Using says TMDB reads go to TMDB itself right now.
func (f *Fallback) Using() bool {
	if f == nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.using
}

// down says the server failed a short while ago.
func (f *Fallback) down() bool {
	if f == nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return time.Now().Before(f.until)
}

// held is the route to TMDB itself while the server counts as down.
func (f *Fallback) held(ctx context.Context) (TMDBRoute, bool) {
	if !f.down() {
		return TMDBRoute{}, false
	}
	return f.route(ctx)
}

// failed is told a read to the server failed with err. When the server is
// down and a key is saved, it gives the route to TMDB itself.
func (f *Fallback) failed(ctx context.Context, err error) (TMDBRoute, bool) {
	if !serverDown(ctx, err) {
		return TMDBRoute{}, false
	}
	r, ok := f.route(ctx)
	if !ok {
		return TMDBRoute{}, false
	}
	hold := f.Hold
	if hold <= 0 {
		hold = fallbackHold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.until = time.Now().Add(hold)
	if !f.using {
		f.using = true
		log.Printf("metadata: the metadata server is not answering (%v); TMDB lookups use your own TMDB key until it is back", err)
	}
	return r, true
}

// answered is told the server answered a read.
func (f *Fallback) answered() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.until = time.Time{}
	if f.using {
		f.using = false
		log.Printf("metadata: the metadata server answers again; TMDB lookups go through it again")
	}
}
