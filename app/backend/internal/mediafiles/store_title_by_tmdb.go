package mediafiles

import (
	"context"
	"database/sql"
	"errors"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// TitleByTMDB reads the kept (not removed) Library title with this TMDB id
// into dest; ok is false when the Library holds none.
func TitleByTMDB(ctx context.Context, db database.Querier, kind, tmdbID string, dest *Title) (bool, error) {
	var id int64
	err := db.QueryRowContext(ctx, "SELECT id FROM titles WHERE kind = ? AND state != 'removed' AND json_extract(source_ids, '$.tmdb') = ? ORDER BY id LIMIT 1",
		kind, tmdbID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, LoadTitle(ctx, db, id, dest)
}
