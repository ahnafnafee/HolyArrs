package mediafiles

import (
	"context"
	"encoding/json"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// briefSlotStates reads the slot states of movies for the brief titles list,
// by title id and in slot order. ids nil reads every movie's slots; otherwise
// only the slots of those titles are read.
func briefSlotStates(ctx context.Context, store *database.Store, ids []int64) (map[int64][]BriefSlot, error) {
	query, args := `SELECT i.title_id, s.state FROM slots s
		JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id WHERE t.kind = 'movie' ORDER BY s.id`, []any{}
	if ids != nil {
		raw, _ := json.Marshal(ids)
		query, args = `SELECT i.title_id, s.state FROM slots s
		JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id
		WHERE t.kind = 'movie' AND t.id IN (SELECT value FROM json_each(?)) ORDER BY s.id`, []any{string(raw)}
	}
	rows, err := store.Read().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	slots := map[int64][]BriefSlot{}
	for rows.Next() {
		var id int64
		var st string
		if err := rows.Scan(&id, &st); err != nil {
			return nil, err
		}
		slots[id] = append(slots[id], BriefSlot{State: st})
	}
	return slots, rows.Err()
}
