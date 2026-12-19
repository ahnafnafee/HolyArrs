package mediaservers

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// saveImportedPlays adds the plays not already there and says how many it added.
func saveImportedPlays(ctx context.Context, store *database.Store, server int64, plays []importedPlay) (int, error) {
	added := 0
	err := store.Write(ctx, func(tx *sql.Tx) error {
		added = 0
		keys, err := mediafiles.TitlesBySourceID(ctx, tx)
		if err != nil {
			return err
		}
		for _, p := range plays {
			title := playbackTitle(playbackSample{kind: p.kind, guids: p.guids}, keys)
			res, err := tx.ExecContext(ctx, insertImported,
				server, p.session, p.account, p.item, title, playbackText(p.title, 500), playbackText(p.person, 160),
				playbackText(p.device, 160), p.method, p.watched, database.FormatTime(p.started), database.FormatTime(p.stopped),
				database.FormatTime(p.stopped), p.library,
				// Bounded by start time, so the check reads the history index, not every play.
				server, database.FormatTime(p.started.Add(-tautulliLongest)), database.FormatTime(p.stopped),
				p.session, tautulliSession+"%", p.account, p.item, database.FormatTime(p.started.Add(-tautulliOverlap)))
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			added += int(n)
		}
		return nil
	})
	return added, err
}

// insertImported adds a Tautulli play unless that row, or a play HolyArrs
// recorded itself over the same time (even one first seen late), is already there.
const insertImported = `INSERT INTO plex_playbacks(media_server_id, session_key, account_key, item_key, title_id,
				title, person, device, method, state, position_ms, duration_ms, watch_ms, started_at, seen_at, ended_at, library)
				SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?, 'unknown', 0, 0, ?, ?, ?, ?, ?
				WHERE NOT EXISTS (SELECT 1 FROM plex_playbacks WHERE media_server_id = ? AND started_at BETWEEN ? AND ? AND (session_key = ?
					OR (session_key NOT LIKE ? AND account_key = ? AND item_key = ? AND seen_at >= ?)))`
