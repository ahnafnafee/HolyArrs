package mediafiles

import (
	"context"
	"database/sql"
)

// TrackFileLeft says whether a download for slotIDs still holds a music file
// whose track no import could tell, while one of those tracks has no file and
// is still looked for, here or in another release. It may be the only copy of
// that track, so cleanup keeps the download. A file placed by hand since, a
// bonus track beside a whole album, covers and logs hold nothing.
func TrackFileLeft(ctx context.Context, db *sql.DB, downloadID int64, slotIDs []int64) (left bool, err error) {
	err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM imports i, json_each(i.plan) st
		WHERE i.download_id = ?1 AND json_extract(st.value, '$.unread') = 1
		AND NOT EXISTS (SELECT 1 FROM imports j, json_each(j.result) r WHERE j.id > i.id
			AND json_extract(r.value, '$.source_file') = json_extract(st.value, '$.source_file')
			AND json_extract(r.value, '$.outcome') = 'placed'))
		AND EXISTS (SELECT 1 FROM slots s JOIN items it ON it.id = s.item_id JOIN versions v ON v.id = s.version_id
			WHERE s.id IN (SELECT value FROM json_each(?2)) AND s.file_id IS NULL AND s.state != 'removed'
			AND `+SlotKeptSQL("it.keep_up_to_date = 1")+`)`, downloadID, slotList(slotIDs)).Scan(&left)
	return left, err
}

// TracksOnly says every Slot in slotIDs, of at least one, is a music track.
func TracksOnly(ctx context.Context, db *sql.DB, slotIDs []int64) (only bool, err error) {
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) > 0 AND SUM(it.kind != 'track') = 0 FROM slots s JOIN items it ON it.id = s.item_id
		WHERE s.id IN (SELECT value FROM json_each(?1))`, slotList(slotIDs)).Scan(&only)
	return only, err
}
