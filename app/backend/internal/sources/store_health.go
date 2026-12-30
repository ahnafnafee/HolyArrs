package sources

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// searchCallsSince counts the searches asked of a Source after since.
func searchCallsSince(ctx context.Context, q database.Querier, sourceID int64, since string) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM source_calls WHERE source_id = ? AND op = 'search' AND at > ?", sourceID, since).Scan(&n)
	return n, err
}

// picksSQL lists when a Source's picks after since were made: Releases that
// reached a Download, those chosen but not yet downloaded, and followed group
// Releases sent. Its arguments are the Source and since, three times over.
const picksSQL = `SELECT d.created_at AS at FROM downloads d JOIN releases r ON r.id = d.release_id WHERE r.source_id = ? AND d.created_at > ?
	UNION ALL SELECT r.updated_at FROM releases r WHERE r.source_id = ? AND r.state = 'chosen' AND r.updated_at > ?
		AND NOT EXISTS (SELECT 1 FROM downloads d WHERE d.release_id = r.id)
	UNION ALL SELECT g.sent_at FROM group_releases g WHERE g.source_id = ? AND g.sent_at > ?`

// pickedSince reports whether picksSQL counts this Release after since.
func pickedSince(ctx context.Context, q database.Querier, releaseID int64, since string) (bool, error) {
	var yes bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM downloads WHERE release_id = ? AND created_at > ?)
		OR EXISTS (SELECT 1 FROM releases r WHERE r.id = ? AND r.state = 'chosen' AND r.updated_at > ?
			AND NOT EXISTS (SELECT 1 FROM downloads d WHERE d.release_id = r.id))`, releaseID, since, releaseID, since).Scan(&yes)
	return yes, err
}

// overSQL is true for a Download that is over and has no files to come: it
// failed, is gone from its Downloader, or was removed, by a person too.
const overSQL = "d.state IN ('failed', 'vanished', 'cleaned')"

// anySlotFollows reports whether one of the Slots points at a Download that is not over.
func anySlotFollows(ctx context.Context, q database.Querier, slotIDs []int64) (yes bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM slots s JOIN downloads d ON d.id = s.active_download_id
		WHERE s.id IN (SELECT value FROM json_each(?)) AND NOT (`+overSQL+`))`, jsonText(slotIDs)).Scan(&yes)
	return yes, err
}

// forgetEndedDownloadTx unties the Slot from a Download that is over.
func forgetEndedDownloadTx(tx *sql.Tx, slotID int64) error {
	_, err := tx.Exec(`UPDATE slots SET active_download_id = NULL WHERE id = ? AND active_download_id IN (SELECT d.id FROM downloads d WHERE `+overSQL+`)`, slotID)
	return err
}

// picksSince counts a Source's picks after since.
func picksSince(ctx context.Context, q database.Querier, sourceID int64, since string) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM ("+picksSQL+")", sourceID, since, sourceID, since, sourceID, since).Scan(&n)
	return n, err
}

// storeCall writes one call to a Source and drops the calls older than the
// keep time and the oldest ones past maxCallsPerSource.
func storeCall(ctx context.Context, s *database.Store, sourceID int64, op string, took time.Duration, ok bool, errorKind string, now time.Time) {
	_ = s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("INSERT INTO source_calls(source_id, at, op, ok, ms, error_kind) VALUES (?, ?, ?, ?, ?, ?)",
			sourceID, database.FormatTime(now), op, ok, took.Milliseconds(), errorKind); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM source_calls WHERE source_id = ? AND at < ?", sourceID, database.FormatTime(now.Add(-keepCalls))); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM source_calls WHERE source_id = ? AND id <= (SELECT id FROM source_calls WHERE source_id = ?
			ORDER BY id DESC LIMIT 1 OFFSET ?)`, sourceID, sourceID, maxCallsPerSource)
		return err
	})
}

// callSummariesSQL never reads the stored Releases one by one: a large
// Library keeps hundreds of thousands of them, and on a slow disk that took
// minutes. The newest Release is the one with the highest id. Which Source a
// picked Release came from is read from the releases_source index alone. The
// calls are read once for the last failure: by index, a Source that never
// fails has each of its calls looked up on its own.
const callSummariesSQL = `WITH picks(release_id, at, recent) AS MATERIALIZED (
		SELECT release_id, created_at, created_at > ? FROM downloads WHERE release_id IS NOT NULL
		UNION ALL SELECT r.id, r.updated_at, r.updated_at > ? AND NOT EXISTS (SELECT 1 FROM downloads d WHERE d.release_id = r.id)
			FROM releases r WHERE r.state = 'chosen'),
	picked(source_id, last, recent) AS MATERIALIZED (
		SELECT r.source_id, max(p.at), sum(p.recent) FROM releases r INDEXED BY releases_source CROSS JOIN picks p ON p.release_id = r.id GROUP BY r.source_id),
	failed(source_id, last) AS MATERIALIZED (
		SELECT source_id, max(at) FROM source_calls NOT INDEXED WHERE ok = 0 AND at >= ? GROUP BY source_id)
	SELECT s.id,
		(SELECT max(at) FROM source_calls c WHERE c.source_id = s.id AND c.at >= ? AND c.ok = 1),
		f.last,
		(SELECT count(*) FROM source_calls c WHERE c.source_id = s.id AND c.at >= ?),
		(SELECT count(*) FROM source_calls c WHERE c.source_id = s.id AND c.at >= ? AND c.ok = 0),
		(SELECT COALESCE(CAST(avg(ms) AS INTEGER), 0) FROM source_calls c WHERE c.source_id = s.id AND c.at >= ? AND c.ok = 1),
		(SELECT r.created_at FROM releases r WHERE r.source_id = s.id ORDER BY r.id DESC LIMIT 1),
		p.last, COALESCE(p.recent, 0)
		FROM sources s LEFT JOIN picked p ON p.source_id = s.id LEFT JOIN failed f ON f.source_id = s.id`

// callSummaries reads the calls since day for every Source, by id; the last
// success and failure are looked for since kept, the picks since month.
func callSummaries(ctx context.Context, db *sql.DB, kept, day, month string) (map[int64]Summary, error) {
	rows, err := db.QueryContext(ctx, callSummariesSQL, month, month, kept, kept, day, day, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]Summary{}
	for rows.Next() {
		var id int64
		var x Summary
		if err := rows.Scan(&id, &x.LastSuccess, &x.LastFailure, &x.Calls, &x.Failures, &x.AvgMS, &x.LastResult, &x.LastGrab, &x.Grabs); err != nil {
			return nil, err
		}
		out[id] = x
	}
	return out, rows.Err()
}

// callsPerDay counts a Source's calls, failures and average time of
// successes for each day from the given day on.
func callsPerDay(ctx context.Context, db *sql.DB, sourceID int64, from string) ([]Day, error) {
	rows, err := db.QueryContext(ctx, `SELECT substr(at, 1, 10) d, count(*), count(CASE WHEN ok = 0 THEN 1 END),
		COALESCE(CAST(avg(CASE WHEN ok = 1 THEN ms END) AS INTEGER), 0)
		FROM source_calls WHERE source_id = ? AND at >= ? GROUP BY d`, sourceID, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Day
	for rows.Next() {
		var x Day
		if err := rows.Scan(&x.Day, &x.Calls, &x.Failures, &x.AvgMS); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}

// grabsPerDay counts the Releases of a Source chosen on each day from the
// given day on.
func grabsPerDay(ctx context.Context, db *sql.DB, sourceID int64, from string) (map[string]int, error) {
	rows, err := db.QueryContext(ctx, `SELECT substr(updated_at, 1, 10) d, count(*) FROM releases
		WHERE source_id = ? AND state = 'chosen' AND updated_at >= ? GROUP BY d`, sourceID, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var d string
		var n int
		if err := rows.Scan(&d, &n); err != nil {
			return nil, err
		}
		out[d] = n
	}
	return out, nil
}

// recentCalls lists a Source's last 20 calls, newest first.
func recentCalls(ctx context.Context, db *sql.DB, sourceID int64) ([]Call, error) {
	rows, err := db.QueryContext(ctx, `SELECT at, op, ok, ms, error_kind FROM source_calls WHERE source_id = ? ORDER BY at DESC, id DESC LIMIT 20`, sourceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Call{}
	for rows.Next() {
		var c Call
		if err := rows.Scan(&c.At, &c.Op, &c.OK, &c.MS, &c.ErrorKind); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// releaseSeen says whether a Release of that name from the Source came from
// the feed or is still waiting to be picked. A feed Release that was refused
// is not seen: seeders, age and size change, so each feed check judges it
// again, and so is one passed over only because its Source had no pick left.
// Its id comes back so the new verdict updates the same record.
func releaseSeen(ctx context.Context, q database.Querier, sourceID int64, name string) (bool, int64, error) {
	var seen bool
	var refused int64
	err := q.QueryRowContext(ctx, `SELECT
				EXISTS (SELECT 1 FROM releases WHERE source_id = ? AND name = ?
					AND ((found_by = 'feed' AND NOT `+lookAgainSQL+`) OR state = 'judged')),
				COALESCE((SELECT MAX(id) FROM releases WHERE source_id = ? AND name = ?
					AND found_by = 'feed' AND `+lookAgainSQL+`), 0)`,
		sourceID, name, sourceID, name).Scan(&seen, &refused)
	return seen, refused, err
}

// lookAgainSQL picks the stored feed Releases a feed check judges again.
const lookAgainSQL = `(state = 'refused' OR state = 'passed_over' AND verdict LIKE '%"source_limit"%' AND verdict NOT LIKE '%"removed_by_hand"%')`

const releasesSeenBatchSQL = `SELECT r.name,
	MAX(CASE WHEN (r.found_by = 'feed' AND NOT ` + lookAgainSQL + `) OR r.state = 'judged' THEN 1 ELSE 0 END),
	COALESCE(MAX(CASE WHEN r.found_by = 'feed' AND ` + lookAgainSQL + ` THEN r.id END), 0)
FROM releases r
WHERE r.source_id = ? AND r.name IN (SELECT value FROM json_each(?))
GROUP BY r.name`

type seenRelease struct {
	seen    bool
	refused int64
}

// releasesSeen checks a batch of feed items for one Source in a single query.
func releasesSeen(ctx context.Context, q database.Lister, sourceID int64, items []Item) (map[string]seenRelease, error) {
	if len(items) == 0 {
		return nil, nil
	}
	seenNames := make(map[string]struct{}, len(items))
	names := make([]string, 0, len(items))
	for _, it := range items {
		if _, ok := seenNames[it.Title]; !ok {
			seenNames[it.Title] = struct{}{}
			names = append(names, it.Title)
		}
	}
	raw, err := json.Marshal(names)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, releasesSeenBatchSQL, sourceID, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]seenRelease, len(names))
	for rows.Next() {
		var name string
		var seenInt int
		var refused int64
		if err := rows.Scan(&name, &seenInt, &refused); err != nil {
			return nil, err
		}
		out[name] = seenRelease{seen: seenInt != 0, refused: refused}
	}
	return out, rows.Err()
}

const filesByIDWhereSQL = "id IN (SELECT value FROM json_each(?))"

// loadFilesByID loads present or non-present Files by id in one query.
func loadFilesByID(ctx context.Context, db database.Lister, ids []int64) (map[int64]mediafiles.File, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	fs, err := database.Select[mediafiles.File](ctx, db, "files", filesByIDWhereSQL, string(raw))
	if err != nil {
		return nil, err
	}
	out := make(map[int64]mediafiles.File, len(fs))
	for _, f := range fs {
		out[f.ID] = f
	}
	return out, nil
}

// newClient makes a Source's Client, which records its calls and starts with
// the ones already made in its window: the site counts those too. old is the
// Client from before the Source was changed, nil after a start; at another
// address or with another key nothing is used up yet.
func (s *Searcher) newClient(sourceID int64, cfg Config, old *Client) *Client {
	cfg.Observe = func(op string, took time.Duration, err error) {
		Record(context.Background(), s.Store, sourceID, op, took, err)
	}
	c := New(cfg)
	switch {
	case old != nil && (old.cfg.URL != cfg.URL || old.cfg.APIKey != cfg.APIKey):
	case old != nil && old.cfg.PerWindow > 0 && old.cfg.Window >= c.cfg.Window:
		old.mu.Lock()
		c.hits = slices.Clone(old.hits)
		old.mu.Unlock()
	default:
		c.hits = pastCalls(s.Store, sourceID, c.cfg.PerWindow, c.cfg.Window, time.Now())
	}
	return c
}

// pastCalls are the times of a Source's newest recorded calls within window
// of now, oldest first and at most limit. No limit needs none, and a record
// that cannot be read never stops a search.
func pastCalls(s *database.Store, sourceID int64, limit int, window time.Duration, now time.Time) []time.Time {
	if limit <= 0 {
		return nil
	}
	rows, err := s.Read().Query("SELECT at FROM source_calls WHERE source_id = ? AND at > ? AND at <= ? ORDER BY at DESC LIMIT ?",
		sourceID, database.FormatTime(now.Add(-window)), database.FormatTime(now), limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []time.Time
	for rows.Next() {
		var at string
		if rows.Scan(&at) != nil {
			break
		}
		if t, err := time.Parse(database.TimeLayout, at); err == nil {
			out = append(out, t)
		}
	}
	slices.Reverse(out)
	return out
}
