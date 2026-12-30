package discover

import (
	"context"
	"database/sql"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

type homeCountsKey struct {
	kinds  string
	max    string
	hidden string
}

func makeHomeCountsKey(kinds []string, max metadata.View) homeCountsKey {
	hidden := max.HiddenKinds()
	hiddenNames := make([]string, 0, len(hidden))
	for _, k := range hidden {
		if s, ok := k.(string); ok {
			hiddenNames = append(hiddenNames, s)
		}
	}
	return homeCountsKey{
		kinds:  strings.Join(kinds, ","),
		max:    max.Max,
		hidden: strings.Join(hiddenNames, ","),
	}
}

type homeCountsEntry struct {
	at      string
	nextAir string
	counts  map[string]homeLibraryKind
}

// homeCountsCache keeps Your Library counts in memory for one Store.LibraryTag
// revision until either a relevant write lands or an episode air_date passes.
type homeCountsCache struct {
	mu    sync.Mutex
	rev   string
	by    map[homeCountsKey]homeCountsEntry
	query func(context.Context, *sql.DB, string, []any, string, []string) (map[string]homeLibraryKind, string, error)
}

func (c *homeCountsCache) get(rev string, key homeCountsKey, nowStr string) (map[string]homeLibraryKind, bool) {
	if rev == "" {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rev != rev {
		return nil, false
	}
	e, ok := c.by[key]
	if !ok {
		return nil, false
	}
	// Reject requests from before the snapshot was read so an older request
	// never reuses counts from past an air_date boundary it has not reached.
	if nowStr < e.at || (e.nextAir != "" && nowStr >= e.nextAir) {
		return nil, false
	}
	return maps.Clone(e.counts), true
}

func (c *homeCountsCache) put(rev string, key homeCountsKey, at, nextAir string, counts map[string]homeLibraryKind) {
	if rev == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rev != rev {
		c.by = map[homeCountsKey]homeCountsEntry{}
		c.rev = rev
	} else if prev, ok := c.by[key]; ok && prev.at > at {
		// Keep the newer snapshot so a slower older request cannot roll the window back.
		return
	}
	if c.by == nil {
		c.by = map[homeCountsKey]homeCountsEntry{}
	}
	c.by[key] = homeCountsEntry{
		at:      at,
		nextAir: nextAir,
		counts:  maps.Clone(counts),
	}
}

func (h *Handlers) cachedHomeLibraryCounts(ctx context.Context, where string, args []any, now time.Time, kinds []string, max metadata.View) (map[string]homeLibraryKind, error) {
	nowStr := database.FormatTime(now)
	key := makeHomeCountsKey(kinds, max)
	rev := h.Store.LibraryTag()
	if counts, ok := h.libCounts.get(rev, key, nowStr); ok {
		return counts, nil
	}
	queryFn := h.libCounts.query
	if queryFn == nil {
		queryFn = homeLibraryCountsWithNextAir
	}
	counts, nextAir, err := queryFn(ctx, h.Store.Read(), where, args, nowStr, kinds)
	if err != nil {
		return nil, err
	}
	// Publish only when no relevant write started or finished during the read.
	if rev != "" && h.Store.LibraryTag() == rev {
		h.libCounts.put(rev, key, nowStr, nextAir, counts)
	}
	return counts, nil
}
