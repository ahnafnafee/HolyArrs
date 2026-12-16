package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Owned titles: the movies and shows in the Plex, Jellyfin and Emby
// libraries the owner counts as owned, read by the ids the server matched
// them to, so Explore, title pages and Requests show them as had without
// HolyArrs holding the files (as Seerr marks them Available).

// ownedRun lets one owned read run at a time and ends a background one.
type ownedRun struct {
	reading sync.Mutex
	mu      sync.Mutex
	stop    context.CancelFunc
	// copies remembers each server's last quality read (under reading).
	copies map[int64]copiesRead
}

// cancel ends a background read, if one is going.
func (o *ownedRun) cancel() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.stop != nil {
		o.stop()
	}
}

// ownsKind says the server kind has libraries that can count as owned.
func ownsKind(kind string) bool {
	return kind == "plex" || kind == "jellyfin" || kind == "emby" || kind == "silo"
}

// ReadOwned reads the owned libraries of every switched-on server and keeps
// their titles, a whole pass per server: a server that fails keeps the
// titles of its last whole pass.
func (l *Linker) ReadOwned(ctx context.Context) error {
	ctx = background(ctx)
	l.owned.reading.Lock()
	defer l.owned.reading.Unlock()
	ms, err := enabledServers(ctx, l.Store.Read())
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range ms {
		keys := ownedLibraries(ctx, l.Store.Read(), m.ID)
		if len(keys) == 0 || m.TokenSecretID == nil || !ownsKind(m.Kind) {
			continue
		}
		rows, err := l.ownedPass(ctx, m, keys)
		if err == nil {
			err = replaceOwned(ctx, l.Store, m.ID, rows, time.Now().UTC())
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Printf("media servers: %s: owned titles: %v", m.Name, err)
			errs = append(errs, fmt.Errorf("%s: %w", m.Name, err))
			continue
		}
		// The qualities are an extra: without them the titles still count,
		// and the last read ones are kept.
		if !l.copiesDue(ctx, m, keys) {
			continue
		}
		if err := l.saveCopies(ctx, m, keys); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Printf("media servers: %s: owned qualities: %v", m.Name, err)
		}
	}
	return errors.Join(errs...)
}

// ownedPass lists every movie and show in the server's owned libraries by
// each of its ids. A library no longer on the server is left out.
func (l *Linker) ownedPass(ctx context.Context, m domain.MediaServer, keys []string) (map[ownedRow]string, error) {
	rows := map[ownedRow]string{}
	add := func(kind, item string, ids []string) {
		for _, id := range ids {
			rows[ownedRow{kind: kind, ref: id}] = item
		}
	}
	if m.Kind == "plex" {
		secs, err := l.plexSections(ctx, m)
		if err != nil {
			return nil, err
		}
		for _, s := range secs {
			if !slices.Contains(keys, s.Key) {
				continue
			}
			if err := l.plexWalk(ctx, m, s, func(kind string, it plexItem, ids []string) { add(kind, it.ratingKey, ids) }); err != nil {
				return nil, err
			}
		}
		return rows, nil
	}
	libs, err := l.Libraries(ctx, m)
	if err != nil {
		return nil, err
	}
	if m.Kind == "silo" {
		for _, lib := range libs {
			typ := map[string]string{"movie": "movie", "show": "series"}[lib.Kind]
			if typ == "" || !slices.Contains(keys, lib.Key) {
				continue
			}
			kind := lib.Kind
			if err := l.siloWalk(ctx, m, lib.Key, typ, func(item string, ids []string) { add(kind, item, ids) }); err != nil {
				return nil, err
			}
		}
		return rows, nil
	}
	for _, lib := range libs {
		itemType := map[string]string{"movie": "Movie", "show": "Series"}[lib.Kind]
		if itemType == "" || !slices.Contains(keys, lib.Key) {
			continue
		}
		kind := lib.Kind
		if err := l.jellyWalk(ctx, m, lib.Key, itemType, func(item string, ids []string) { add(kind, item, ids) }); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

// ReadOwnedSoon reads the owned titles now, in the background, so switching
// a library on does not wait for the next scheduled read.
func (l *Linker) ReadOwnedSoon() {
	if l.Paused {
		return
	}
	l.mu.Lock()
	stopped := l.stopped
	l.mu.Unlock()
	if stopped { // shutting down: Wait would wait for it
		return
	}
	l.owned.mu.Lock()
	if l.owned.stop != nil {
		l.owned.stop() // a newer read replaces one still going
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	l.owned.stop = cancel
	l.wg.Add(1)
	l.owned.mu.Unlock()
	go func() {
		defer l.wg.Done()
		defer cancel()
		jobs.Guard("media_servers", func() {
			if err := l.ReadOwned(ctx); err != nil && ctx.Err() == nil {
				log.Printf("media servers: owned titles: %v", err)
			}
		})
	}()
}

// pickOwned saves which of the server's libraries count as owned and reads
// them now (in the background).
func (h *Handlers) pickOwned(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in struct {
		Keys []string `json:"keys"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil || len(in.Keys) > 200 {
		webserver.Fail(w, http.StatusBadRequest, `send {"keys": ["..."]}`)
		return
	}
	m, err := getServer(r.Context(), h.Store.Read(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ownsKind(m.Kind) {
		webserver.Fail(w, http.StatusBadRequest, "only Plex, Jellyfin, Emby and Silo libraries can count as owned")
		return
	}
	keys := []string{}
	for _, k := range in.Keys {
		k = strings.TrimSpace(k)
		if k != "" && len(k) <= 200 && !strings.Contains(k, "\n") && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	if err := saveOwnedLibraries(r.Context(), h.Store, id, keys, actorOf(r)); err != nil {
		internalError(w, err)
		return
	}
	reading := len(keys) > 0 && m.Enabled
	if reading {
		h.Linker.ReadOwnedSoon()
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"keys": keys, "reading": reading})
}
