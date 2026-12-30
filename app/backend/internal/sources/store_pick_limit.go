package sources

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// pickAt is when the Source's pick number k after since was made, oldest first from 0.
func pickAt(ctx context.Context, q database.Querier, sourceID int64, since string, k int) (time.Time, error) {
	var at string
	if err := q.QueryRowContext(ctx, "SELECT at FROM ("+picksSQL+") ORDER BY at LIMIT 1 OFFSET ?",
		sourceID, since, sourceID, since, sourceID, since, k).Scan(&at); err != nil {
		return time.Time{}, err
	}
	return time.Parse(database.TimeLayout, at)
}

// releaseSource reads a Release's Source.
func releaseSource(ctx context.Context, q database.Querier, releaseID int64) (sourceID int64, err error) {
	err = q.QueryRowContext(ctx, "SELECT source_id FROM releases WHERE id = ?", releaseID).Scan(&sourceID)
	return sourceID, err
}

// sourcesOfReleases is the Source of each of the Releases.
func sourcesOfReleases(ctx context.Context, q database.Lister, ids []int64) (map[int64]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, source_id FROM releases WHERE id IN (SELECT value FROM json_each(?))", jsonText(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var id, source int64
		if err := rows.Scan(&id, &source); err != nil {
			return nil, err
		}
		out[id] = source
	}
	return out, rows.Err()
}

// loseForSlotTx says in the Release's verdict that it lost this Slot's pick, so
// the Slot's next search takes a feed Release back as a candidate (feedLosers).
func loseForSlotTx(tx *sql.Tx, releaseID, slotID int64) error {
	_, err := tx.Exec(`UPDATE releases SET verdict = json_set(verdict, '$.by_slot."' || ? || '".outcome', 'passed_over') WHERE id = ?`, slotID, releaseID)
	return err
}

// noteLimitWaitTx adds the limit to a Release's verdict reasons, and reports
// whether it was not there yet.
func noteLimitWaitTx(ctx context.Context, tx *sql.Tx, releaseID int64, reason string) (bool, error) {
	res, err := tx.ExecContext(ctx, `UPDATE releases SET verdict = json_insert(json_set(verdict, '$.reasons', coalesce(json_extract(verdict, '$.reasons'), json('[]'))), '$.reasons[#]', json(?))
		WHERE id = ? AND NOT EXISTS (SELECT 1 FROM json_each(verdict, '$.reasons') WHERE json_extract(value, '$.rule') = ? AND json_extract(value, '$.effect') = 'hold')`, reason, releaseID, limitRule)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// groupStillAuto reports whether a followed group Release is unsent and its group
// still downloads on its own from a Source that is not turned off.
func groupStillAuto(ctx context.Context, q database.Querier, id int64) bool {
	var yes bool
	err := q.QueryRowContext(ctx, `SELECT g.sent_at IS NULL AND f.auto_download AND s.state <> 'disabled' FROM group_releases g
		JOIN followed_groups f ON f.id = g.group_id JOIN sources s ON s.id = g.source_id WHERE g.id = ?`, id).Scan(&yes)
	return err == nil && yes
}

// claimGroupTx marks a followed group Release sent before it is, so its pick
// counts at once, and gives back what it said before for a send that fails.
func claimGroupTx(ctx context.Context, tx *sql.Tx, id int64, now time.Time) (before sql.NullString, err error) {
	if err = tx.QueryRowContext(ctx, "SELECT sent_at FROM group_releases WHERE id = ?", id).Scan(&before); err != nil {
		return before, err
	}
	_, err = tx.ExecContext(ctx, "UPDATE group_releases SET sent_at = ? WHERE id = ?", database.FormatTime(now), id)
	return before, err
}

// unclaimGroupTx puts back what claimGroupTx found.
func unclaimGroupTx(ctx context.Context, tx *sql.Tx, id int64, before sql.NullString) error {
	_, err := tx.ExecContext(ctx, "UPDATE group_releases SET sent_at = ? WHERE id = ?", before, id)
	return err
}
