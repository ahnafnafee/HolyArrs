package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// Neighbour is a Version with something in a folder: its own folder, or a file.
type Neighbour struct {
	VersionID int64
	Folder    string
	Shared    bool   // its folder is marked as shared
	Path      string // the file; "" when Folder itself is in there
	Note      bool   // a scan only noted the file
}

// scanNote is true for a file that a scan only noted on a Version.
const scanNote = `f.origin = 'found' AND f.slot_ids = '[]'`

const inLibrary = `EXISTS (SELECT 1 FROM titles t WHERE t.id = v.title_id AND t.state != 'removed')`

// neighbourFolders and neighbourFiles ask for what is inside folder ?3 of
// Library folder ?2, and for Version ?1 itself. '0' comes right after '/', so
// they read one stretch.
const (
	neighbourFolders = `SELECT v.id, v.folder_name, v.shared_folder, '', 0 FROM versions v
		WHERE v.id = ?1 OR v.library_folder_id = ?2 AND lower(v.folder_name) > lower(?3) || '/' AND lower(v.folder_name) < lower(?3) || '0' AND ` + inLibrary
	neighbourFiles = `SELECT v.id, v.folder_name, v.shared_folder, f.relative_path, ` + scanNote + `
		FROM files f JOIN versions v ON v.id = f.version_id
		WHERE f.state IN ('present','missing') AND lower(f.relative_path) > lower(?3) || '/' AND lower(f.relative_path) < lower(?3) || '0'
		AND v.library_folder_id = ?2 AND v.id != ?1 AND ` + inLibrary
)

// Neighbours lists what the Versions in the Library have in folder of a
// Library folder: first those with their own folder inside it, and Version id
// itself, then the files of the others.
func Neighbours(ctx context.Context, db database.Lister, id, libraryFolderID int64, folder string) ([]Neighbour, error) {
	var out []Neighbour
	for _, q := range []string{neighbourFolders, neighbourFiles} {
		if err := addNeighbours(ctx, db, &out, q, id, libraryFolderID, folder); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func addNeighbours(ctx context.Context, db database.Lister, out *[]Neighbour, query string, args ...any) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var n Neighbour
		if err := rows.Scan(&n.VersionID, &n.Folder, &n.Shared, &n.Path, &n.Note); err != nil {
			return err
		}
		*out = append(*out, n)
	}
	return rows.Err()
}

const fileOfOthers = `SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id
	WHERE f.state IN ('present','missing') AND lower(f.relative_path) = lower(?1) AND (?2 OR f.relative_path = ?1)
	AND NOT (` + scanNote + `) AND v.library_folder_id = ?3 AND v.id != ?4 AND v.title_id != ?5 AND ` + inLibrary

// FileOfOthers says another Version in the same Library folder also has the
// File, not only as a scan's note. Versions of title whole don't count. fold is
// for a disk that ignores case.
func FileOfOthers(ctx context.Context, db database.Querier, libraryFolderID int64, f File, whole int64, fold bool) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, fileOfOthers, f.RelativePath, fold, libraryFolderID, f.VersionID, whole).Scan(&n)
	return n > 0, err
}

// filesOfOthers is fileOfOthers for a list of Files in one read.
const filesOfOthers = `SELECT a.id, max(f.relative_path = a.relative_path) FROM json_each(?1) j CROSS JOIN files a ON a.id = j.value
	CROSS JOIN versions av ON av.id = a.version_id CROSS JOIN files f CROSS JOIN versions v ON v.id = f.version_id
	WHERE f.state IN ('present','missing') AND lower(f.relative_path) = lower(a.relative_path)
	AND NOT (` + scanNote + `) AND v.library_folder_id = av.library_folder_id AND v.id != av.id AND ` + inLibrary + ` GROUP BY a.id`

// FilesOfOthers lists which of the Files another Version in the same Library
// folder also has: true when the path is the same to the letter, false when
// only upper and lower case differ.
func FilesOfOthers(ctx context.Context, db database.Lister, fileIDs []int64) (map[int64]bool, error) {
	ids, err := json.Marshal(fileIDs)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, filesOfOthers, string(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		var exact bool
		if err := rows.Scan(&id, &exact); err != nil {
			return nil, err
		}
		out[id] = exact
	}
	return out, rows.Err()
}

// LibraryFolderAt is the id of the Library folder at path.
func LibraryFolderAt(ctx context.Context, db database.Querier, path string) (id int64, err error) {
	err = db.QueryRowContext(ctx, "SELECT id FROM library_folders WHERE path = ?", path).Scan(&id)
	return id, err
}

// ShareIfOthers marks a movie's Version as shared when another movie has the
// same folder, and takes the mark off when none has. Movies that lie loose in
// a Library folder have no folder to share.
func ShareIfOthers(tx *sql.Tx, versionID int64) error {
	_, err := tx.Exec(`UPDATE versions AS o SET shared_folder = EXISTS (SELECT 1 FROM versions v WHERE v.library_folder_id = o.library_folder_id
		AND lower(v.folder_name) = lower(o.folder_name) AND v.title_id != o.title_id AND o.folder_name != '' AND `+inLibrary+`)
		WHERE id = ? AND title_id IN (SELECT id FROM titles WHERE kind = 'movie')`, versionID)
	return err
}

// ShareWithMovies marks a Version as sharing folder with the movies there.
func ShareWithMovies(tx *sql.Tx, versionID, libraryFolderID int64, folder string) error {
	_, err := tx.Exec(`UPDATE versions SET shared_folder = 1 WHERE title_id IN (SELECT id FROM titles WHERE kind = 'movie') AND (id = ? OR library_folder_id = ? AND lower(folder_name) = lower(?))`, versionID, libraryFolderID, folder)
	return err
}

// DropNotesAt removes the scan's notes of the file at rel in a Library folder.
func DropNotesAt(tx *sql.Tx, libraryFolderID int64, rel string) error {
	_, err := tx.Exec(`DELETE FROM files AS f WHERE lower(f.relative_path) = lower(?) AND f.state IN ('present','missing')
		AND f.version_id IN (SELECT id FROM versions WHERE library_folder_id = ?) AND `+scanNote, rel, libraryFolderID)
	return err
}

// DropNote removes one scan's note; a real File stays.
func DropNote(tx *sql.Tx, fileID int64) error {
	_, err := tx.Exec("DELETE FROM files AS f WHERE f.id = ? AND "+scanNote, fileID)
	return err
}
