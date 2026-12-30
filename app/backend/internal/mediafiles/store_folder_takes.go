package mediafiles

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// FolderTakes is true when new titles of kind can go to the Library folder.
func FolderTakes(ctx context.Context, q database.Querier, id int64, kind string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM library_folders WHERE id = ? AND kind = ? AND stand_in = 0 AND look_only = 0", id, kind).Scan(&n)
	return n > 0, err
}

// HasFolder is true when there is a Library folder of kind, the stand-in one
// of titles kept without a folder included.
func HasFolder(ctx context.Context, q database.Querier, kind string) (bool, error) {
	var has bool
	err := q.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM library_folders WHERE kind = ?)", kind).Scan(&has)
	return has, err
}
