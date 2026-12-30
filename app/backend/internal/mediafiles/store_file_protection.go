package mediafiles

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// ProtectedAt reports whether a File of the Version at one of the paths is
// protected, so the File that replaces it can keep that choice.
func ProtectedAt(ctx context.Context, q database.Querier, versionID int64, paths ...string) (bool, error) {
	var n int
	for _, p := range paths {
		if err := q.QueryRowContext(ctx, "SELECT count(*) FROM files WHERE version_id = ? AND relative_path = ? AND protected = 1", versionID, p).Scan(&n); err != nil || n > 0 {
			return n > 0, err
		}
	}
	return false, nil
}

// TakeNotesAtTx removes found, unlinked, or non-present file rows of a Version
// at a path so an import can record the file it put there, and reports whether
// any removed row was protected so the new file keeps that protection.
func TakeNotesAtTx(ctx context.Context, tx *sql.Tx, versionID int64, path string) (bool, error) {
	const notes = `version_id = ? AND relative_path = ? AND (slot_ids = '[]' OR origin = 'found' OR state != 'present')`
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM files WHERE protected = 1 AND "+notes, versionID, path).Scan(&n); err != nil {
		return false, err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM files WHERE "+notes, versionID, path)
	return n > 0, err
}

// ProtectAt marks the present Files of the Version at the path protected.
func ProtectAt(ctx context.Context, q database.Execer, versionID int64, path string) error {
	_, err := q.ExecContext(ctx, "UPDATE files SET protected = 1 WHERE version_id = ? AND relative_path = ? AND state = 'present'", versionID, path)
	return err
}

// FileProtected reports whether the File is a protected copy.
func FileProtected(ctx context.Context, q database.Querier, fileID int64) (bool, error) {
	var protected int
	err := q.QueryRowContext(ctx, "SELECT protected FROM files WHERE id = ?", fileID).Scan(&protected)
	return protected == 1, err
}

const (
	insertFoundDeleteSQL = `DELETE FROM files WHERE lower(relative_path) = lower(?) AND relative_path = ? AND state IN ('present', 'missing') AND version_id IN
		(SELECT v.id FROM versions v JOIN titles t ON t.id = v.title_id WHERE v.library_folder_id = ? AND t.state = 'removed')`
	presentFileAtSQL = `SELECT count(*) FROM files WHERE lower(relative_path) = lower(?) AND relative_path = ? AND state IN ('present', 'missing') AND state = 'present'`
)

// InsertFoundTx records a file found on disk in a Library folder. A removed
// title that still has it recorded lets go of it, so it has one owner.
func InsertFoundTx(ctx context.Context, tx *sql.Tx, libraryFolderID int64, f *File, by domain.Actor) (int64, error) {
	if _, err := tx.ExecContext(ctx, insertFoundDeleteSQL, f.RelativePath, f.RelativePath, libraryFolderID); err != nil {
		return 0, err
	}
	return database.Insert(tx, "files", f, by)
}

// PresentFileAt reports whether a present File sits at the Library-relative path.
func PresentFileAt(ctx context.Context, q database.Querier, rel string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, presentFileAtSQL, rel, rel).Scan(&n)
	return n > 0, err
}

// TitleFileRef is the relative path and stored byte size of a present File.
type TitleFileRef struct {
	RelativePath string
	SizeBytes    int64
}

// PresentTitleFiles returns the present Files belonging to titleID inside
// libraryFolderPath, used when checking whether a multi-file torrent still
// feeds another Library file.
func PresentTitleFiles(ctx context.Context, q database.Lister, titleID int64, libraryFolderPath string) ([]TitleFileRef, error) {
	if titleID == 0 || libraryFolderPath == "" {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT f.relative_path, f.size
		FROM files f
		JOIN versions v ON v.id = f.version_id
		JOIN library_folders lf ON lf.id = v.library_folder_id
		WHERE v.title_id = ? AND lf.path = ? AND f.state = 'present' AND f.role = 'main'`, titleID, libraryFolderPath)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TitleFileRef
	for rows.Next() {
		var r TitleFileRef
		if err := rows.Scan(&r.RelativePath, &r.SizeBytes); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
