package library

import (
	"context"
	"database/sql"
)

// unpinArtwork unpins a title's picture of one kind.
func unpinArtwork(ctx context.Context, tx *sql.Tx, titleID int64, kind string) error {
	_, err := tx.ExecContext(ctx, "UPDATE media_artwork SET pinned = 0 WHERE title_id = ? AND kind = ?", titleID, kind)
	return err
}
