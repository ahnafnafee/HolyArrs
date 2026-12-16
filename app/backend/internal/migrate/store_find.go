package migrate

import (
	"context"
	"database/sql"
)

// knownAddresses are the addresses of the latest Snapshots and of the
// Downloaders already added, at most 20 of each.
func knownAddresses(ctx context.Context, db *sql.DB) []string {
	rows, err := db.QueryContext(ctx,
		`SELECT address FROM (SELECT address, id FROM migrate_snapshots ORDER BY id DESC LIMIT 20)
		 UNION ALL SELECT url FROM (SELECT url FROM downloaders ORDER BY id LIMIT 20)`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a sql.NullString
		if rows.Scan(&a) == nil && a.Valid {
			out = append(out, a.String)
		}
	}
	return out
}

// titleNameYear is a title's name and year (0 when none); zeros when it cannot be read.
func titleNameYear(ctx context.Context, db *sql.DB, id int64) (name string, year int) {
	_ = db.QueryRowContext(ctx, "SELECT name, COALESCE(year, 0) FROM titles WHERE id = ?", id).Scan(&name, &year)
	return name, year
}
