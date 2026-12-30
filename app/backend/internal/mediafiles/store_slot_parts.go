package mediafiles

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// slotPairs is the Slots of two episodes, by Version.
func slotPairs(ctx context.Context, tx *sql.Tx, a, b int64) (map[int64][2]*Slot, error) {
	slots, err := database.Select[Slot](ctx, tx, "slots", "item_id IN (?, ?)", a, b)
	if err != nil {
		return nil, err
	}
	out := map[int64][2]*Slot{}
	for i := range slots {
		s, p := &slots[i], out[slots[i].VersionID]
		if s.ItemID == a {
			p[0] = s
		} else {
			p[1] = s
		}
		out[s.VersionID] = p
	}
	return out, nil
}

// JoinSlotsTx makes the episode part one with the episode into, of which it is
// a later part: a File both hold is into's alone, and each Version's own Keep
// up to date choice counts for both. A File or Download only part has stays on
// it. It returns the Files whose Slots changed.
func JoinSlotsTx(ctx context.Context, tx *sql.Tx, part, into int64) ([]int64, error) {
	pairs, err := slotPairs(ctx, tx, part, into)
	if err != nil {
		return nil, err
	}
	var files []int64
	for _, p := range pairs {
		if p[0] == nil || p[1] == nil {
			continue
		}
		if a, b := p[0].KeepUpToDate, p[1].KeepUpToDate; a != nil && b != nil && *a != *b || (a == nil) != (b == nil) {
			// One that wants it wins; else it follows the episode's own.
			if _, err := tx.ExecContext(ctx, "UPDATE slots SET keep_up_to_date = ? WHERE id = ?", sql.NullInt64{Int64: 1, Valid: a != nil && *a || b != nil && *b}, p[1].ID); err != nil {
				return nil, err
			}
		}
		if p[0].FileID == nil || p[1].FileID == nil || *p[0].FileID != *p[1].FileID || p[0].ActiveDownloadID != nil {
			continue
		}
		if _, err := tx.ExecContext(ctx, "UPDATE slots SET file_id = NULL, good_enough = 0, held_release_id = NULL, state = 'wanted' WHERE id = ?", p[0].ID); err != nil {
			return nil, err
		}
		files = append(files, *p[1].FileID)
	}
	return files, nil
}

// ShareSlotsTx gives the episode to, a further part of the episode from, the
// File from has in each Version and that Version's own Keep up to date choice.
// It returns the Files that now hold both.
func ShareSlotsTx(ctx context.Context, tx *sql.Tx, from, to int64) ([]int64, error) {
	pairs, err := slotPairs(ctx, tx, from, to)
	if err != nil {
		return nil, err
	}
	var files []int64
	for _, p := range pairs {
		if p[0] == nil || p[1] == nil {
			continue
		}
		if _, err := tx.ExecContext(ctx, "UPDATE slots SET keep_up_to_date = ? WHERE id = ?", p[0].KeepUpToDate, p[1].ID); err != nil {
			return nil, err
		}
		if p[0].FileID == nil || p[1].FileID != nil || p[1].ActiveDownloadID != nil {
			continue
		}
		if err := ShareFileTx(tx, p[1].ID, *p[0]); err != nil {
			return nil, err
		}
		files = append(files, *p[0].FileID)
	}
	return files, nil
}

// RefreshFileSlotsTx writes on a File the Slots that hold it.
func RefreshFileSlotsTx(ctx context.Context, tx *sql.Tx, fileID int64) error {
	_, err := tx.ExecContext(ctx, "UPDATE files SET slot_ids = (SELECT json_group_array(id) FROM slots WHERE file_id = files.id) WHERE id = ?", fileID)
	return err
}
