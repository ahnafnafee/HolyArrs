package downloads

import (
	"context"
	"encoding/json"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// StatesForIDs reads only the states needed to order active downloads in the Library.
func StatesForIDs(ctx context.Context, db database.Lister, ids []int64) (map[int64]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := database.Select[struct {
		ID    int64  `db:"id"`
		State string `db:"state"`
	}](ctx, db, "downloads", "id IN (SELECT value FROM json_each(?))", string(raw))
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(rows))
	for _, row := range rows {
		out[row.ID] = row.State
	}
	return out, nil
}
