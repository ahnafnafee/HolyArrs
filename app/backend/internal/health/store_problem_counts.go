package health

import (
	"context"
	"database/sql"
)

// ProblemCounts counts the health checks by their confirmed state.
func ProblemCounts(ctx context.Context, db *sql.DB) (map[string]int, error) {
	return countBy(ctx, db, "SELECT confirmed, count(*) FROM health_checks GROUP BY confirmed")
}

// countBy reads a "name, count" query.
func countBy(ctx context.Context, db *sql.DB, query string) (map[string]int, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var name string
		var n int
		if err := rows.Scan(&name, &n); err != nil {
			return nil, err
		}
		out[name] = n
	}
	return out, rows.Err()
}
