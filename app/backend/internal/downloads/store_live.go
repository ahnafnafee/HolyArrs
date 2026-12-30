package downloads

import (
	"context"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// LiveTorrents lists the info hashes, in lower case, that a send would refuse
// as another Download's (see sendSkip), each with the Release it came from (0
// when unknown). A Downloader removed or switched off holds none back.
func (m *Manager) LiveTorrents(ctx context.Context) (map[string]int64, error) {
	db := m.Store.Read()
	followed, err := mediafiles.FollowedDownloads(ctx, db)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT id, external_id, COALESCE(release_id, 0), `+rowBusy+` FROM downloads WHERE external_id <> ''
		AND downloader_id IN (SELECT id FROM downloaders WHERE protocol = 'torrent' AND removed = 0 AND state != 'disabled')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id, rel int64
		var hash string
		var busy bool
		if err := rows.Scan(&id, &hash, &rel, &busy); err != nil {
			return nil, err
		}
		if busy || followed[id] {
			out[strings.ToLower(hash)] = rel
		}
	}
	return out, rows.Err()
}

// IsLive says whether a Download is still in its Downloader and followed, so
// its files may yet arrive.
func (m *Manager) IsLive(ctx context.Context, id int64) bool {
	ended, err := endedDownloads(ctx, m.Store.Read(), []int64{id})
	return err == nil && !ended[id]
}
