package music

import (
	"cmp"
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Music's background work (the artist package copy, the read-ahead and the
// covers stored ahead) serves music pages, so it waits until music is used: a
// music Library folder exists, or somebody opened a music page since the start.
// Until then a server with only movies and shows asks and stores nothing.

// musicUsedCheck is how often the waiting work looks for a first music folder.
// A visit ends the wait at once.
const musicUsedCheck = time.Minute

// musicVisit is closed by the first visit to a music page.
type musicVisit struct {
	once sync.Once
	mu   sync.Mutex
	c    chan struct{}
	// check replaces musicUsedCheck in tests.
	check time.Duration
}

func (v *musicVisit) opened() chan struct{} {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.c == nil {
		v.c = make(chan struct{})
	}
	return v.c
}

// visit notes that a page made of music shelves is opened. Artist and album
// pages don't pass here: the web app fetches those ahead for links on screen.
func (h *Handlers) visit(page http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.KidMax(r).NoMusic() {
			h.visited.once.Do(func() { close(h.visited.opened()) })
		}
		page(w, r)
	}
}

// musicUsed says whether anybody uses music here; never while Music is off.
func (h *Handlers) musicUsed(ctx context.Context) bool {
	if !h.PartIsOn(parts.Music) {
		return false
	}
	select {
	case <-h.visited.opened():
		return true
	default:
	}
	if h.Store == nil {
		return false
	}
	has, err := mediafiles.HasFolder(ctx, h.Store.Read(), "music")
	return err == nil && has
}

// waitMusicUsed waits until music is used; false when ctx ended first.
func (h *Handlers) waitMusicUsed(ctx context.Context) bool {
	every := cmp.Or(h.visited.check, musicUsedCheck)
	opened := h.visited.opened()
	for !h.musicUsed(ctx) {
		t := time.NewTimer(every)
		select {
		case <-ctx.Done():
			t.Stop()
			return false
		case <-opened:
			t.Stop()
			opened = nil // with Music off a visit is not enough: look on the timer
		case <-t.C:
		}
	}
	return ctx.Err() == nil
}
