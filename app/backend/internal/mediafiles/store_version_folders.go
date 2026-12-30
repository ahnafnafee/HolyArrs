package mediafiles

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// VersionFolderTaken says a Version of a title still in the Library uses
// folder in Library folder lfID, matched without regard to case: the check
// adding a Version makes, so a dry run can say what the real run will do.
func VersionFolderTaken(ctx context.Context, q database.Querier, lfID int64, folder string) (bool, error) {
	var ok bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM versions WHERE library_folder_id = ? AND lower(folder_name) = lower(?)
		AND title_id IN (SELECT id FROM titles WHERE state != 'removed'))`, lfID, folder).Scan(&ok)
	return ok, err
}

// FolderlessVersions lists the Versions whose stored folder may follow the
// naming settings: a named, unshared folder in a movie or show Library folder
// that is not flat, on a title still in the Library, with no File yet.
func FolderlessVersions(ctx context.Context, q database.Lister) ([]Version, error) {
	return database.Select[Version](ctx, q, "versions",
		`folder_name != '' AND shared_folder = 0
		 AND library_folder_id IN (SELECT id FROM library_folders WHERE kind IN ('movie', 'show') AND flat = 0)
		 AND title_id IN (SELECT id FROM titles WHERE state != 'removed')
		 AND NOT EXISTS (SELECT 1 FROM files WHERE files.version_id = versions.id) ORDER BY id`)
}

// LoadLibraryFolder reads one Library folder by id into dest.
func LoadLibraryFolder(ctx context.Context, q database.Querier, id int64, dest *LibraryFolder) error {
	return database.Get(ctx, q, "library_folders", id, dest)
}

// VersionFolderNames lists the folder names every Version in Library folder
// lfID uses; a row that fails to read is skipped.
func VersionFolderNames(ctx context.Context, q database.Lister, lfID int64) ([]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT folder_name FROM versions WHERE library_folder_id = ?", lfID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if rows.Scan(&n) == nil {
			names = append(names, n)
		}
	}
	return names, nil
}

// VersionFoldersNotFor lists the folder names in Library folder lfID that title
// titleID, being added with a main copy of this label, can't have. It leaves out
// the main folder of a deleted title only when that is the same title, known by
// an id they share, and the same kind of copy: the folder of a 4K copy, or one
// named after another copy's label, is for that copy, and one marked as shared
// may hold other films.
func VersionFoldersNotFor(ctx context.Context, q database.Lister, lfID, titleID int64, label string, fourK bool) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT v.folder_name FROM versions v JOIN titles t ON t.id = v.title_id
		WHERE v.library_folder_id = ? AND NOT (t.state = 'removed' AND v.is_main = 1 AND v.shared_folder = 0 AND v.four_k = ?
			AND (v.label = ? OR substr(v.folder_name, -length(v.label) - 3) != ' [' || v.label || ']')
			AND EXISTS (SELECT 1 FROM titles n, json_each(n.source_ids) a JOIN json_each(t.source_ids) b
				ON a.key = b.key AND a.value = b.value WHERE n.id = ? AND n.kind = t.kind AND a.value != ''))`, lfID, fourK, label, titleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

// SetVersionFolderName stores a new folder name for Version id.
func SetVersionFolderName(ctx context.Context, q database.Execer, id int64, name string) error {
	_, err := q.ExecContext(ctx, "UPDATE versions SET folder_name = ? WHERE id = ?", name, id)
	return err
}
