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

// SetVersionFolderName stores a new folder name for Version id.
func SetVersionFolderName(ctx context.Context, q database.Execer, id int64, name string) error {
	_, err := q.ExecContext(ctx, "UPDATE versions SET folder_name = ? WHERE id = ?", name, id)
	return err
}
