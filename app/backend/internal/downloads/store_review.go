package downloads

import (
	"context"
	"database/sql"
	"sort"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// stuckReviewSlots lists up to 500 Slots left in Review on a download that is
// gone or already ended.
func stuckReviewSlots(ctx context.Context, db *sql.DB) ([]int64, error) {
	waiting, err := mediafiles.SlotsOnDownload(ctx, db, mediafiles.SlotNeedsADecision)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for sid, did := range waiting {
		var state string
		err := db.QueryRowContext(ctx, "SELECT state FROM downloads WHERE id = ?", did).Scan(&state)
		if err == sql.ErrNoRows || (err == nil && (state == "cleaned" || state == "vanished")) {
			ids = append(ids, sid)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) > 500 {
		ids = ids[:500]
	}
	return ids, nil
}
