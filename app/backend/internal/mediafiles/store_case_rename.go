package mediafiles

import (
	"context"
	"database/sql"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// FollowCaseRename stores f's new path, unless another record has it. The
// Version's folder follows when follows accepts its old and new name.
func FollowCaseRename(ctx context.Context, store *database.Store, f File, libraryFolderID int64, to string, size int64, now, actor string, follows func(old, renamed string) bool) (File, error) {
	err := store.Write(ctx, func(tx *sql.Tx) error {
		var taken bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM files f JOIN versions v ON v.id = f.version_id
			WHERE f.id != ? AND f.relative_path = ? AND v.library_folder_id = ?
			AND (f.version_id = ? OR f.state IN ('present', 'missing')))`, f.ID, to, libraryFolderID, f.VersionID).Scan(&taken); err != nil || taken {
			return err
		}
		if _, err := tx.Exec("UPDATE files SET relative_path = ?, size = ?, updated_at = ?, updated_by = json(?) WHERE id = ?",
			to, size, now, actor, f.ID); err != nil {
			return err
		}
		var v Version
		if err := database.Get(ctx, tx, "versions", f.VersionID, &v); err != nil {
			return err
		}
		parts := strings.Split(to, "/")
		n := strings.Count(v.FolderName, "/") + 1
		if v.FolderName != "" && n < len(parts) {
			if folder := strings.Join(parts[:n], "/"); follows(v.FolderName, folder) {
				if _, err := tx.Exec("UPDATE versions SET folder_name = ?, updated_at = ?, updated_by = json(?) WHERE id = ?",
					folder, now, actor, v.ID); err != nil {
					return err
				}
			}
		}
		f.RelativePath, f.Size = to, size
		return nil
	})
	return f, err
}
