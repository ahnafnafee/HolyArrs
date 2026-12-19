package mediafiles

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// AdoptedVersionIDs lists the Versions that hold at least one present File
// moved over from another app or adopted from disk.
func AdoptedVersionIDs(ctx context.Context, q database.Lister) ([]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT DISTINCT version_id FROM files WHERE origin = 'adopted' AND state = 'present'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// InspectedCodecVersionIDs are the Versions with a present file whose
// inspection read a video codec.
func InspectedCodecVersionIDs(ctx context.Context, q database.Lister) ([]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT DISTINCT version_id FROM files WHERE state = 'present' AND coalesce(json_extract(media_info, '$.video_codec'), '') <> ''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SettledAdoptedSlots excludes files replaced since adoption and Slots
// already handling another release.
func SettledAdoptedSlots(ctx context.Context, q database.Lister, versionID int64) ([]Slot, error) {
	return database.Select[Slot](ctx, q, "slots", `version_id = ? AND state IN ('in_library','better_wanted')
		AND active_download_id IS NULL AND held_release_id IS NULL
		AND file_id IN (SELECT id FROM files WHERE version_id = ? AND origin = 'adopted' AND state = 'present')`, versionID, versionID)
}
