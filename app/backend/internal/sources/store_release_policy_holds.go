package sources

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// policyOwners maps the Slots of a Release to the provider recorded as holding
// each (verdict.policy_holds, Slot id to provider id).
func policyOwners(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, releaseID int64) (map[int64]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT j.key, COALESCE(CAST(j.value AS TEXT), '') FROM releases r, json_each(r.verdict, '$.policy_holds') j
		WHERE r.id = ? AND j.type = 'text'`, releaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var key, provider string
		if err := rows.Scan(&key, &provider); err != nil {
			return nil, err
		}
		if id, err := strconv.ParseInt(key, 10, 64); err == nil && provider != "" {
			out[id] = provider
		}
	}
	return out, rows.Err()
}

// dropPolicyHoldTx forgets a requeued Slot in its Release's verdict: its policy
// hold and its place on the pick list. Slots held for other reasons stay listed.
func dropPolicyHoldTx(tx *sql.Tx, releaseID, slotID int64) error {
	if _, err := tx.Exec(`UPDATE releases SET verdict = json_remove(verdict, '$.policy_holds."' || ? || '"'),
		updated_at = ?, updated_by = ? WHERE id = ?`, strconv.FormatInt(slotID, 10), database.FormatTime(time.Now()), actorText(domain.System), releaseID); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE releases SET verdict = json_set(verdict, '$.pick_slot_ids', (
			SELECT json_group_array(value) FROM json_each(json_extract(verdict, '$.pick_slot_ids')) WHERE value != ?))
		WHERE id = ? AND json_type(verdict, '$.pick_slot_ids') = 'array'`, slotID, releaseID)
	return err
}
