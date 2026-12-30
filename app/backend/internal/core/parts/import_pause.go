package parts

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// While an import from the old apps runs, nothing searches, grabs or adds
// titles on its own: titles a list sync or downloads auto-add brought in
// mid-run were searched for although the import was about to bring their
// files (#1884). The pause is read from the moves table, not saved, so it
// ends with the import, and a move whose Job is gone (a crash or restart)
// never holds anything.

// ImportBusySQL counts moves and undos still running. A move or undo whose
// Job is gone does not count; migrate's Recover fails it at start.
const ImportBusySQL = `SELECT count(*) FROM moves m LEFT JOIN jobs a ON a.id = m.job_id LEFT JOIN jobs u ON u.id = m.undo_job_id
	WHERE (m.state IN ('queued', 'running') AND (m.job_id IS NULL OR a.state IN ('queued', 'running')))
	OR (m.undo_state IN ('queued', 'running') AND (m.undo_job_id IS NULL OR u.state IN ('queued', 'running')))`

// ImportPauseKinds are the Job kinds that wait while an import runs:
// automatic and held-release searches, grabs and the list syncs.
var ImportPauseKinds = map[string]bool{
	"feed_check": true, "grab_held": true, "search_missing": true, "search_album": true,
	"search_slot": true, "search_season": true, "send_group": true,
	"sync_plex_watchlists": true, "sync_wetrakr_watchlists": true, "sync_outside_lists": true,
}

// ImportRunning reports whether an import or its undo runs now (false when
// unreadable, so a broken read never stops searching).
func ImportRunning(ctx context.Context, q database.Querier) bool {
	var n int
	return q.QueryRowContext(ctx, ImportBusySQL).Scan(&n) == nil && n > 0
}

// importCache keeps the last ImportRunning answer for a moment, since the
// queue asks on every claim.
type importCache struct {
	at   atomic.Int64 // unix nanos of the last read
	busy atomic.Bool
}

const importCacheFor = 2 * time.Second

func (c *Control) importOn() bool {
	if c.Store == nil {
		return false
	}
	now := time.Now().UnixNano()
	if now-c.imp.at.Load() < int64(importCacheFor) {
		return c.imp.busy.Load()
	}
	b := ImportRunning(context.Background(), c.Store.Read())
	c.imp.busy.Store(b)
	c.imp.at.Store(now)
	return b
}
