package mediafiles

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// ShowFolderMainFiles lists the present main files of a title's Versions in
// one show folder, in path order.
func ShowFolderMainFiles(ctx context.Context, db database.Lister, titleID, libraryFolderID int64, folder string) ([]File, error) {
	return database.Select[File](ctx, db, "files", `state = 'present' AND role = 'main'
		AND version_id IN (SELECT id FROM versions WHERE title_id = ? AND library_folder_id = ? AND folder_name = ?)
		ORDER BY relative_path`, titleID, libraryFolderID, folder)
}

// TitleEpisodes lists the episodes of a title that are not dropped.
func TitleEpisodes(ctx context.Context, db database.Lister, titleID int64) ([]Item, error) {
	return database.Select[Item](ctx, db, "items", "title_id = ? AND kind = 'episode' AND dropped_at IS NULL", titleID)
}

// HeldEpisodes is the episodes each file of the title fills now.
func HeldEpisodes(ctx context.Context, db database.Lister, titleID int64) (map[int64][]int64, error) {
	rows, err := db.QueryContext(ctx, `SELECT s.file_id, s.item_id FROM slots s JOIN items i ON i.id = s.item_id
		WHERE i.title_id = ? AND s.file_id IS NOT NULL ORDER BY s.item_id`, titleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]int64{}
	for rows.Next() {
		var f, e int64
		if err := rows.Scan(&f, &e); err != nil {
			return nil, err
		}
		out[f] = append(out[f], e)
	}
	return out, rows.Err()
}
