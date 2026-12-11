package sources

import (
	"database/sql"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// setPolicyHoldTx makes the Slots hold the Release with no end and names the
// provider that owns each hold. Other Slots' owners stay.
func setPolicyHoldTx(tx *sql.Tx, releaseID int64, slotIDs []int64, provider string) error {
	owners := map[string]string{}
	for _, id := range slotIDs {
		if err := mediafiles.SetSlotHeldIndefinitelyTx(tx, id, releaseID); err != nil {
			return err
		}
		owners[strconv.FormatInt(id, 10)] = provider
	}
	_, err := tx.Exec(`UPDATE releases SET verdict = json_patch(COALESCE(verdict, '{}'),
		json_object('policy_holds', json_patch(COALESCE(json_extract(verdict, '$.policy_holds'), '{}'), json(?)))) WHERE id = ?`, jsonText(owners), releaseID)
	return err
}

// clearPolicyHoldsTx forgets the policy ownership of the Slots on the Release,
// as when a Slot settles another way. Owners of other Slots stay.
func clearPolicyHoldsTx(tx *sql.Tx, releaseID int64, slotIDs ...int64) error {
	for _, id := range slotIDs {
		if _, err := tx.Exec(`UPDATE releases SET verdict = json_remove(verdict, '$.policy_holds."' || ? || '"')
			WHERE id = ? AND json_type(verdict, '$.policy_holds."' || ? || '"') IS NOT NULL`, id, releaseID, id); err != nil {
			return err
		}
	}
	return nil
}

// refusePolicySlotTx records on the Release's verdict that a release policy
// refused it for one Slot (by_slot.<slot>.policy_refused). Other Slots' entries and
// the Release's state stay, as siblings may still hold it.
func refusePolicySlotTx(tx *sql.Tx, releaseID, slotID int64, why string) error {
	entry := map[string]any{"policy_refused": why, "passed": false, "outcome": "refused"}
	_, err := tx.Exec(`UPDATE releases SET verdict = json_patch(COALESCE(verdict, '{}'),
		json_object('by_slot', json_patch(COALESCE(json_extract(verdict, '$.by_slot'), '{}'), json_object(?, json(?))))) WHERE id = ?`,
		strconv.FormatInt(slotID, 10), jsonText(entry), releaseID)
	if err != nil {
		return err
	}
	return clearPolicyHoldsTx(tx, releaseID, slotID)
}

// policyRefusedFor is the reason a release policy refused the Release for the Slot, or "".
func policyRefusedFor(verdict map[string]any, slotID int64) string {
	by, _ := verdict["by_slot"].(map[string]any)
	one, _ := by[strconv.FormatInt(slotID, 10)].(map[string]any)
	why, _ := one["policy_refused"].(string)
	return why
}
