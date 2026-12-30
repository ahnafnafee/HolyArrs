package mediafiles

import (
	"context"
	"database/sql"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// Two cuts of one movie kept in one folder, each its own Version (#1790).

// MoveFoundNoteTx moves found note fileID from Version from to Version to,
// clearing why it was left over.
func MoveFoundNoteTx(ctx context.Context, tx *sql.Tx, fileID, from, to int64) error {
	_, err := tx.ExecContext(ctx, "UPDATE files SET version_id = ?, leftover_reason = NULL, leftover_dismissed = 0 WHERE id = ? AND version_id = ?", to, fileID, from)
	return err
}

// PutFoundNoteBackTx undoes MoveFoundNoteTx for a note still found.
func PutFoundNoteBackTx(ctx context.Context, tx *sql.Tx, f File, from int64) error {
	_, err := tx.ExecContext(ctx, "UPDATE files SET version_id = ?, leftover_reason = ?, leftover_dismissed = ? WHERE id = ? AND version_id = ? AND origin = 'found'",
		f.VersionID, f.LeftoverReason, f.LeftoverDismissed, f.ID, from)
	return err
}

// VersionHasLinkedFile says Version id holds a present file that is not a
// found note.
func VersionHasLinkedFile(ctx context.Context, q database.Querier, id int64) bool {
	var n int
	_ = q.QueryRowContext(ctx, "SELECT count(*) FROM files WHERE version_id = ? AND origin != 'found' AND state = 'present'", id).Scan(&n)
	return n > 0
}

// MoreThanOneNotes lists Version id's present found notes left over as one
// of several videos in its folder.
func MoreThanOneNotes(ctx context.Context, q database.Lister, id int64) ([]File, error) {
	return database.Select[File](ctx, q, "files", "version_id = ? AND origin = 'found' AND state = 'present' AND leftover_reason = 'movie_more_than_one'", id)
}

// TitleHasFile says a Version of title titleID, or Version versionID, has
// a file at rel.
func TitleHasFile(ctx context.Context, q database.Querier, rel string, versionID, titleID int64, wholeTitle bool) bool {
	var n int
	_ = q.QueryRowContext(ctx, "SELECT count(*) FROM files WHERE relative_path = ? AND (version_id = ? OR ? AND version_id IN (SELECT id FROM versions WHERE title_id = ?))",
		rel, versionID, wholeTitle, titleID).Scan(&n)
	return n > 0
}

// CutsFolderScanner says the shared Version v still looks for new videos in
// its folder: the folder holds cuts of one movie only, at least two Versions
// of it, and v is the first of them. A folder shared with other movies (a
// collection) is not.
func CutsFolderScanner(ctx context.Context, q database.Querier, v Version) bool {
	var first int64
	var mine, others int
	err := q.QueryRowContext(ctx, `SELECT coalesce(min(CASE WHEN title_id = ? THEN id END), 0), count(CASE WHEN title_id = ? THEN 1 END), count(CASE WHEN title_id != ? THEN 1 END)
		FROM versions WHERE library_folder_id = ? AND lower(folder_name) = lower(?) AND title_id IN (SELECT id FROM titles WHERE state != 'removed')`,
		v.TitleID, v.TitleID, v.TitleID, v.LibraryFolderID, v.FolderName).Scan(&first, &mine, &others)
	if err != nil || first != v.ID || mine < 2 || others > 0 {
		return false
	}
	n, err := OthersFilesIn(ctx, q, v)
	return err == nil && n == 0
}

// OthersFilesIn counts the files other titles have inside v's folder.
func OthersFilesIn(ctx context.Context, q database.Querier, v Version) (n int, err error) {
	err = q.QueryRowContext(ctx, `SELECT count(*) FROM files f JOIN versions o ON o.id = f.version_id JOIN titles t ON t.id = o.title_id
		WHERE o.library_folder_id = ? AND o.title_id != ? AND t.state != 'removed' AND f.state IN ('present','missing') AND lower(f.relative_path) LIKE lower(?) ESCAPE '\'`,
		v.LibraryFolderID, v.TitleID, strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(v.FolderName)+"/%").Scan(&n)
	return n, err
}
