package mediafiles

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// VersionHold says what one Version of a title still holds.
type VersionHold struct {
	ID              int64
	Main            bool
	LibraryFolderID int64
	Folder          string
	// Filled: a file on disk that a scan did not just note.
	Filled bool
	// Stuck: an old copy waits in the holding folder because it could not be
	// put back; it is often the only one left.
	Stuck bool
	// Notes are the files on disk that a scan only noted.
	Notes []VersionNote
}

// VersionNote is a file a scan noted on a Version, and why it fills nothing.
type VersionNote struct{ Path, Reason string }

// VersionHolds lists what a title's Versions hold, the oldest first.
// holdingPrefix is where the holding folder's paths start.
func VersionHolds(ctx context.Context, q database.Lister, titleID int64, holdingPrefix string) ([]VersionHold, error) {
	var out []VersionHold
	at := map[int64]int{}
	if err := eachRow(ctx, q, func(scan func(...any) error) error {
		var h VersionHold
		err := scan(&h.ID, &h.Main, &h.LibraryFolderID, &h.Folder, &h.Filled, &h.Stuck)
		at[h.ID] = len(out)
		out = append(out, h)
		return err
	}, `SELECT v.id, v.is_main, v.library_folder_id, v.folder_name,
			EXISTS (SELECT 1 FROM files f WHERE f.version_id = v.id AND f.state = 'present' AND NOT (`+scanNote+`)),
			EXISTS (SELECT 1 FROM files f WHERE f.version_id = v.id AND f.hold_unresolved = 1 AND substr(f.relative_path, 1, length(?1)) = ?1)
		FROM versions v WHERE v.title_id = ?2 ORDER BY v.id`, holdingPrefix, titleID); err != nil {
		return nil, err
	}
	err := eachRow(ctx, q, func(scan func(...any) error) error {
		var id int64
		var n VersionNote
		if err := scan(&id, &n.Path, &n.Reason); err != nil {
			return err
		}
		h := &out[at[id]]
		h.Notes = append(h.Notes, n)
		return nil
	}, `SELECT f.version_id, f.relative_path, coalesce(f.leftover_reason, '') FROM files f
		WHERE f.version_id IN (SELECT id FROM versions WHERE title_id = ?) AND f.state = 'present' AND `+scanNote, titleID)
	return out, err
}

func eachRow(ctx context.Context, q database.Lister, each func(scan func(...any) error) error, query string, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := each(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}
