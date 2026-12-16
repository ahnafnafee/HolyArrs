package mediafiles

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// SeasonNumbers lists the season numbers of a title's items.
func SeasonNumbers(ctx context.Context, q database.Lister, titleID int64) ([]int, error) {
	rows, err := q.QueryContext(ctx, "SELECT DISTINCT json_extract(numbers, '$.season') FROM items WHERE title_id = ? AND json_extract(numbers, '$.season') IS NOT NULL", titleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var n int
		if rows.Scan(&n) == nil {
			out = append(out, n)
		}
	}
	return out, rows.Err()
}
