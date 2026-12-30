package mediafiles

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// UnprotectedHeld returns the Library folder and path of a File that is no
// longer in the Library and carries no protection. A stuck hold is not one:
// it is often the only copy.
func UnprotectedHeld(ctx context.Context, db *sql.DB, fileID int64) (root, rel string, err error) {
	err = db.QueryRowContext(ctx, `SELECT lf.path, f.relative_path FROM files f JOIN versions v ON v.id = f.version_id
		JOIN library_folders lf ON lf.id = v.library_folder_id WHERE f.id = ? AND f.state IN ('gone', 'replaced') AND f.protected = 0 AND f.hold_unresolved = 0`, fileID).Scan(&root, &rel)
	return root, rel, err
}

// MarkFileGoneTx records that a held File left the disk, under the path rel.
func MarkFileGoneTx(tx *sql.Tx, fileID int64, rel string, now time.Time, by database.Actor) error {
	_, err := tx.Exec("UPDATE files SET state = 'gone', relative_path = ?, updated_at = ?, updated_by = ? WHERE id = ?",
		rel, database.FormatTime(now), actorJSON(by), fileID)
	return err
}
