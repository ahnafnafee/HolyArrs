package sources

import (
	"context"
	"database/sql"
)

// ForgetSlotsTx lets the Releases found for the Slots go of them, when their
// title becomes another movie, show or artist: search results, held ones and
// the ones turned down for being the wrong title. One that matches no other
// Slot is an old search result from then on, which the daily clean removes.
func ForgetSlotsTx(ctx context.Context, tx *sql.Tx, slotIDs []int64) error {
	if len(slotIDs) == 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `WITH gone AS MATERIALIZED (SELECT value AS id FROM json_each(?)),
		found AS MATERIALIZED (SELECT id FROM releases WHERE EXISTS (SELECT 1 FROM json_each(matched_slot_ids) WHERE value IN (SELECT id FROM gone))),
		left AS MATERIALIZED (SELECT r.id,
			(SELECT json_group_array(value) FROM json_each(r.matched_slot_ids) WHERE value NOT IN (SELECT id FROM gone)) AS slots,
			(SELECT json_group_array(value) FROM json_each(json_extract(r.verdict, '$.turned_down_slot_ids')) WHERE value NOT IN (SELECT id FROM gone)) AS down
			FROM releases r WHERE r.id IN (SELECT id FROM found))
		UPDATE releases SET matched_slot_ids = left.slots,
			state = CASE WHEN left.slots = '[]' AND releases.state IN ('held', 'turned_down') THEN 'passed_over' ELSE releases.state END,
			hold_until = CASE WHEN left.slots = '[]' THEN NULL ELSE hold_until END,
			verdict = CASE WHEN left.down = '[]' THEN json_remove(verdict, '$.turned_down_slot_ids') ELSE json_set(verdict, '$.turned_down_slot_ids', json(left.down)) END
		FROM left WHERE left.id = releases.id`, jsonText(slotIDs))
	return err
}
