package mediafiles

import (
	"context"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// SlotsNeverPacked reports whether the Pick rules of any of the Slots hold
// the "packed" never-trait.
func SlotsNeverPacked(ctx context.Context, q database.Querier, slotIDs []int64) bool {
	if len(slotIDs) == 0 {
		return false
	}
	query := `SELECT 1 FROM slots s JOIN versions v ON v.id = s.version_id JOIN pick_rules p ON p.id = v.pick_rules_id
		WHERE s.id IN (?` + strings.Repeat(",?", len(slotIDs)-1) + `) AND EXISTS (SELECT 1 FROM json_each(p.body, '$.never') WHERE value = 'packed') LIMIT 1`
	args := make([]any, len(slotIDs))
	for i, id := range slotIDs {
		args[i] = id
	}
	var one int
	return q.QueryRowContext(ctx, query, args...).Scan(&one) == nil
}
