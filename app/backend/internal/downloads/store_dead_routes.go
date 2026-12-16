package downloads

import (
	"context"
	"database/sql"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// stalledDownloaders lists the Downloaders (not paused or removed) whose newest
// stall is less than mediafiles.StallWait(1) old and that moved no byte since,
// with when that wait ends. A send alone, or a Download that failed for
// another reason, is not moving: only real progress or a finished Download is.
func (m *Manager) stalledDownloaders(ctx context.Context, now time.Time) (map[int64]time.Time, map[int64]string, error) {
	return StalledDownloaders(ctx, m.Store.Read(), now)
}

// StalledDownloaders is stalledDownloaders for callers outside a Manager, such
// as the health line and the status bar.
func StalledDownloaders(ctx context.Context, db *sql.DB, now time.Time) (map[int64]time.Time, map[int64]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT d.id, d.protocol,
		(SELECT MAX(x.updated_at) FROM downloads x WHERE x.downloader_id = d.id AND x.state = 'failed' AND x.state_reason LIKE ? || '%') AS stalled_at,
		(SELECT MAX(CASE WHEN x.state IN ('finished', 'seeding', 'cleaned') THEN MAX(COALESCE(x.finished_at, ''), COALESCE(x.progress_at, ''))
			WHEN x.progress > 0 AND COALESCE(x.state_reason, '') NOT LIKE ? || '%' THEN COALESCE(x.progress_at, '') ELSE '' END)
			FROM downloads x WHERE x.downloader_id = d.id) AS moved_at
		FROM downloaders d WHERE d.state != 'disabled' AND d.removed = 0`, mediafiles.StallReasonPrefix, mediafiles.StallReasonPrefix)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	stalled, protocol := map[int64]time.Time{}, map[int64]string{}
	for rows.Next() {
		var id int64
		var proto string
		var at, moved sql.NullString
		if err := rows.Scan(&id, &proto, &at, &moved); err != nil {
			return nil, nil, err
		}
		protocol[id] = proto
		t, err := time.Parse(time.RFC3339Nano, at.String)
		if !at.Valid || err != nil || moved.String > at.String {
			continue
		}
		if until := t.Add(mediafiles.StallWait(1)); now.Before(until) {
			stalled[id] = until
		}
	}
	return stalled, protocol, rows.Err()
}

// DeadRoutes tells which protocols have no Downloader that can take a Release
// now: every one of them stalled (stalledDownloaders). The value is when the
// newest stall's wait ends. One Downloader that never stalled, or moved since,
// keeps its protocol out of the map.
func (m *Manager) DeadRoutes(ctx context.Context, now time.Time) (map[string]time.Time, error) {
	stalled, protocol, err := m.stalledDownloaders(ctx, now)
	if err != nil {
		return nil, err
	}
	dead, alive := map[string]time.Time{}, map[string]bool{}
	for id, p := range protocol {
		until, ok := stalled[id]
		if !ok {
			alive[p] = true
		} else if until.After(dead[p]) {
			dead[p] = until
		}
	}
	for p := range alive {
		delete(dead, p)
	}
	return dead, nil
}

// stalledLast moves the Downloaders that stalled behind the others, keeping
// each group's order, so a working one of the same protocol gets the Release.
func stalledLast(dls []domain.Downloader, stalled map[int64]time.Time) []domain.Downloader {
	if len(stalled) == 0 {
		return dls
	}
	out := make([]domain.Downloader, 0, len(dls))
	var later []domain.Downloader
	for _, d := range dls {
		if _, ok := stalled[d.ID]; ok {
			later = append(later, d)
		} else {
			out = append(out, d)
		}
	}
	return append(out, later...)
}
