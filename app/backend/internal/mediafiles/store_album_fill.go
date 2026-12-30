package mediafiles

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// AlbumsToFill lists the albums with a track that is looking, being searched or
// held in the Version, oldest first.
func AlbumsToFill(ctx context.Context, q database.Lister, versionID int64) ([]int64, error) {
	return listIDs(ctx, q, `SELECT DISTINCT p.id FROM slots s JOIN items i ON i.id = s.item_id JOIN parts p ON p.id = i.part_id
		WHERE s.version_id = ? AND s.state IN ('wanted', 'better_wanted', 'searching', 'held') AND p.kind = 'album' AND p.dropped_at IS NULL
		ORDER BY p.release_date, p.id`, versionID)
}

// HeldReleasesOfVersion lists the Releases that Slots of the Version wait on.
func HeldReleasesOfVersion(ctx context.Context, q database.Lister, versionID int64) ([]int64, error) {
	return listIDs(ctx, q, "SELECT DISTINCT held_release_id FROM slots WHERE version_id = ? AND state = 'held' AND held_release_id IS NOT NULL", versionID)
}

// listIDs reads the one id column of a query.
func listIDs(ctx context.Context, q database.Lister, query string, args ...any) ([]int64, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
