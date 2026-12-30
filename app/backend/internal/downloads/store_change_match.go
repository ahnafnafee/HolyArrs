package downloads

import (
	"context"
	"database/sql"
	"encoding/json"
)

// SlotsDownloadingTx says whether a download for any of the Slots is still
// in its Downloader's hands.
func SlotsDownloadingTx(ctx context.Context, tx *sql.Tx, slotIDs []int64) (bool, error) {
	ids, err := json.Marshal(slotIDs)
	if err != nil || len(slotIDs) == 0 {
		return false, err
	}
	var busy bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM downloads d, json_each(d.slot_ids) j
		WHERE d.state IN (`+activeStates+`) AND j.value IN (SELECT value FROM json_each(?)))`, string(ids)).Scan(&busy)
	return busy, err
}
