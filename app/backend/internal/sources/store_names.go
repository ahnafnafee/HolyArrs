package sources

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// CountNamed counts the Sources that carry name (any letter case) other than
// the one with exceptID.
func CountNamed(ctx context.Context, q database.Querier, name string, exceptID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM sources WHERE name = ? COLLATE NOCASE AND id != ?", name, exceptID).Scan(&n)
	return n, err
}

// CountSideNamed counts the Sources other than exceptID that hold an
// indexer one arr app sent under name. bodyKey is the extra key holding
// that app's indexer as sent.
func CountSideNamed(ctx context.Context, q database.Querier, bodyKey, name string, exceptID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM sources WHERE json_extract(json_extract(extra, '$.'||?), '$.name') = ? COLLATE NOCASE AND id != ?",
		bodyKey, name, exceptID).Scan(&n)
	return n, err
}

// SetExtraTx replaces a Source's extra settings, inside the caller's
// transaction.
func SetExtraTx(tx *sql.Tx, id int64, extra string) error {
	_, err := tx.Exec("UPDATE sources SET extra = ? WHERE id = ?", extra, id)
	return err
}

// FoldedIDs are the ids of the Sources folded into this one.
func FoldedIDs(ctx context.Context, q database.Querier, id int64) ([]int64, error) {
	var list string
	err := q.QueryRowContext(ctx, "SELECT coalesce(json_extract(extra, '$.old_app_merged'), '') FROM sources WHERE id = ?", id).Scan(&list)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	var out []int64
	for _, x := range strings.Split(list, ",") {
		if n, err := strconv.ParseInt(x, 10, 64); err == nil {
			out = append(out, n)
		}
	}
	return out, err
}

// SourceName is a Source's name, "" when it cannot be read.
func SourceName(ctx context.Context, q database.Querier, id int64) string {
	var name string
	_ = q.QueryRowContext(ctx, "SELECT name FROM sources WHERE id = ?", id).Scan(&name)
	return name
}
