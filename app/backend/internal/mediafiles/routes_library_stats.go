package mediafiles

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// statsCache keeps the last Library Stats reply for one Store.LibraryTag
// revision and one set of shown kinds. The tag moves on any change to a file,
// version, Slot, title, item or part, which covers the tables the count reads,
// so writes elsewhere (a Downloader check, a queued job) keep the reply.
type statsCache struct {
	mu    sync.Mutex
	key   string
	stats LibraryStats
	// run is the count in progress; callers asking for its key wait for it.
	run *statsRun
	// build counts the files (nil: LibraryStatsOf).
	build func(context.Context, *database.Store, func(string) bool) (LibraryStats, error)
	// waiting, when set, runs as a caller starts to wait for a count.
	waiting func()
}

// statsRun is one count. done closes when it ends; then st is its reply if
// ok, else err says why it failed.
type statsRun struct {
	key  string
	done chan struct{}
	st   LibraryStats
	ok   bool
	err  error
}

// libraryStats answers the Library's files by fact for the kinds whose part is on.
func (h *Handlers) libraryStats(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("bucket") {
		h.libraryStatFiles(w, r)
		return
	}
	st, err := h.keptLibraryStats(r.Context())
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteTaggedJSON(w, r, st)
}

// keptLibraryStats is LibraryStatsOf, kept until the next write to what it
// counts or a part going on or off. Callers asking while the same count runs
// wait for it and take its reply, kept or not: it is never older than the
// revision they asked at.
// The reply is shared with the cache, so callers only read it.
func (h *Handlers) keptLibraryStats(ctx context.Context) (LibraryStats, error) {
	c := &h.stats
	var shown []string
	for _, k := range statKinds {
		if h.KindShown == nil || h.KindShown(k.title) {
			shown = append(shown, k.title)
		}
	}
	keyOf := func() (string, string) {
		rev := h.Store.LibraryTag()
		if rev == "" {
			return "", ""
		}
		return rev, rev + ":" + strings.Join(shown, ",")
	}
	rev, key := keyOf()
	c.mu.Lock()
	for key != "" && c.key != key && c.run != nil && c.run.key == key {
		run, waiting := c.run, c.waiting
		c.mu.Unlock()
		if waiting != nil {
			waiting()
		}
		select {
		case <-run.done:
		case <-ctx.Done():
			return LibraryStats{}, ctx.Err()
		}
		if run.ok {
			return run.st, nil
		}
		// A failed count is shared; only one its caller cut short is tried again,
		// at the current revision, which a newer count may already be reading.
		if run.err != nil && !errors.Is(run.err, context.Canceled) && !errors.Is(run.err, context.DeadlineExceeded) {
			return LibraryStats{}, run.err
		}
		rev, key = keyOf()
		c.mu.Lock()
	}
	if key != "" && c.key == key {
		st := c.stats
		c.mu.Unlock()
		return st, nil
	}
	var run *statsRun
	if key != "" {
		run = &statsRun{key: key, done: make(chan struct{})}
		c.run = run
		defer func() {
			c.mu.Lock()
			if c.run == run {
				c.run = nil
			}
			c.mu.Unlock()
			close(run.done)
		}()
	}
	build := c.build
	c.mu.Unlock()
	if build == nil {
		build = LibraryStatsOf
	}
	st, err := build(ctx, h.Store, func(kind string) bool { return slices.Contains(shown, kind) })
	if err != nil {
		if run != nil {
			run.err = err
		}
		return st, err
	}
	if run != nil {
		run.st, run.ok = st, true
	}
	// Keep it only when no relevant write started or finished during the
	// read, so a reply is never kept under a revision it does not match.
	if key != "" && h.Store.LibraryTag() == rev {
		c.mu.Lock()
		c.key, c.stats = key, st
		c.mu.Unlock()
	}
	return st, nil
}

func (h *Handlers) libraryStatFiles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	value, kindName, factKey := q.Get("bucket"), q.Get("kind"), q.Get("fact")
	kindIndex := slices.IndexFunc(statKinds, func(k struct{ title, name string }) bool { return k.name == kindName })
	factIndex := slices.IndexFunc(statFacts, func(f statFact) bool { return f.key == factKey })
	after, err := libraryCopyInt(r, "after", 0)
	if err != nil || kindIndex < 0 || factIndex < 0 || !statValue.MatchString(value) {
		webserver.Fail(w, http.StatusBadRequest, "no such page")
		return
	}
	kind, fact := statKinds[kindIndex].title, statFacts[factIndex]
	if (h.KindShown != nil && !h.KindShown(kind)) || (fact.video && kind == "artist") {
		webserver.Fail(w, http.StatusBadRequest, "that part is off")
		return
	}
	page, err := libraryStatFiles(r.Context(), h.Store, kind, fact, value, int64(after))
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, page)
}
