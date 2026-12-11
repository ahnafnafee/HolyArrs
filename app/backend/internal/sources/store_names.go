package sources

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// CountNamed counts the Sources that carry name (any letter case) other than
// the one with exceptID.
func CountNamed(ctx context.Context, q database.Querier, name string, exceptID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM sources WHERE name = ? COLLATE NOCASE AND id != ?", name, exceptID).Scan(&n)
	return n, err
}

// CountSideNamed counts the Sources other than exceptID that one arr side
// made from an indexer sent under name. sideKey and bodyKey are the extra
// keys holding the side and the indexer as sent.
func CountSideNamed(ctx context.Context, q database.Querier, sideKey, bodyKey, side, name string, exceptID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM sources WHERE json_extract(extra, '$.'||?) = ? AND json_extract(json_extract(extra, '$.'||?), '$.name') = ? COLLATE NOCASE AND id != ?",
		sideKey, side, bodyKey, name, exceptID).Scan(&n)
	return n, err
}

// SetExtraTx replaces a Source's extra settings, inside the caller's
// transaction.
func SetExtraTx(tx *sql.Tx, id int64, extra string) error {
	_, err := tx.Exec("UPDATE sources SET extra = ? WHERE id = ?", extra, id)
	return err
}
