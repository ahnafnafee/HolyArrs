package accounts

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// AgeLimited lists the people with an age limit.
func AgeLimited(ctx context.Context, q database.Lister) ([]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT id FROM users WHERE max_rating != ''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
