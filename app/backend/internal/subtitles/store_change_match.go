package subtitles

import (
	"context"
	"database/sql"
	"encoding/json"
)

// SearchAgainTx ends the wait before the next search of the Files'
// subtitles: the earlier tries asked for another movie or show.
func SearchAgainTx(ctx context.Context, tx *sql.Tx, fileIDs []int64) error {
	ids, err := json.Marshal(fileIDs)
	if err != nil || len(fileIDs) == 0 {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE subtitles SET state = 'wanted', tries = 0, first_tried_at = NULL, next_try_at = NULL
		WHERE place = 'wish' AND state IN ('wanted', 'none_good_enough') AND file_id IN (SELECT value FROM json_each(?))`, string(ids))
	return err
}
