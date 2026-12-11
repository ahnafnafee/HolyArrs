package mediafiles

import (
	"context"
	"database/sql"
)

// ShowEpisodesOfFile reads the show whose main Version holds the file and
// the episodes the file holds, for the arr API's episode file calls. An
// unknown file, one of another Version or of a removed show gives none.
func ShowEpisodesOfFile(ctx context.Context, db *sql.DB, fileID int64) (int64, []int64, error) {
	rows, err := db.QueryContext(ctx, `SELECT i.title_id, s.item_id FROM slots s
		JOIN versions v ON v.id = s.version_id AND v.is_main = 1
		JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id
		WHERE s.file_id = ? AND t.kind = 'show' AND t.state != 'removed' ORDER BY s.item_id`, fileID)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	var show int64
	var items []int64
	for rows.Next() {
		var t, it int64
		if err := rows.Scan(&t, &it); err != nil {
			return 0, nil, err
		}
		show, items = t, append(items, it)
	}
	return show, items, rows.Err()
}

// SlotsOfFile reads the slots a file fills and their episodes, in episode
// order, for a one-file delete.
func SlotsOfFile(ctx context.Context, db *sql.DB, fileID int64) (slots, items []int64, err error) {
	rows, err := db.QueryContext(ctx, `SELECT s.id, s.item_id FROM slots s JOIN items i ON i.id = s.item_id WHERE s.file_id = ?
		ORDER BY json_extract(i.numbers, '$.season'), json_extract(i.numbers, '$.episode'), s.id`, fileID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sid, it int64
		if err := rows.Scan(&sid, &it); err != nil {
			return nil, nil, err
		}
		slots, items = append(slots, sid), append(items, it)
	}
	return slots, items, rows.Err()
}

// FolderOfFile reads the folder name of the file's own Version and the path
// of its library folder.
func FolderOfFile(ctx context.Context, db *sql.DB, fileID int64) (folder, root string, err error) {
	err = db.QueryRowContext(ctx, `SELECT v.folder_name, lf.path FROM files f JOIN versions v ON v.id = f.version_id
		JOIN library_folders lf ON lf.id = v.library_folder_id WHERE f.id = ?`, fileID).Scan(&folder, &root)
	return folder, root, err
}
