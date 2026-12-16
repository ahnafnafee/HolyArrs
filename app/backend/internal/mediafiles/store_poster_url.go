package mediafiles

import (
	"context"
	"database/sql"
)

// ClearPosterURL forgets where a title's poster came from: the poster shown
// has no public address.
func ClearPosterURL(ctx context.Context, tx *sql.Tx, titleID int64) error {
	_, err := tx.ExecContext(ctx, "UPDATE titles SET poster_url = '' WHERE id = ?", titleID)
	return err
}
