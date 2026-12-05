package mediafiles

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// TitleNameOfItem is the name of the title an item belongs to, "" when unread.
func TitleNameOfItem(ctx context.Context, db *sql.DB, itemID int64) string {
	var name string
	_ = db.QueryRowContext(ctx, "SELECT t.name FROM items i JOIN titles t ON t.id = i.title_id WHERE i.id = ?", itemID).Scan(&name)
	return name
}

// AlbumTracksOf is the album name of a track item and the live track items of
// that album in disc and track order. ok is false when the item is unread;
// tracksOK is false when the tracks could not be read.
func AlbumTracksOf(ctx context.Context, db *sql.DB, itemID int64) (album string, tracks []Item, ok, tracksOK bool) {
	var partID int64
	if db.QueryRowContext(ctx, "SELECT p.id, p.name FROM items i JOIN parts p ON p.id = i.part_id WHERE i.id = ?", itemID).Scan(&partID, &album) != nil {
		return "", nil, false, false
	}
	tracks, err := database.Select[Item](ctx, db, "items", "part_id = ? AND kind = 'track' AND dropped_at IS NULL ORDER BY COALESCE(json_extract(numbers, '$.disc'), 1), COALESCE(json_extract(numbers, '$.track'), 0), id", partID)
	if err != nil {
		return album, nil, true, false
	}
	return album, tracks, true, true
}

// PresentFilesWithRoots reads the present files among ids and the library
// folder path of each of their versions, keyed by version id.
func PresentFilesWithRoots(ctx context.Context, db *sql.DB, ids []int64) ([]File, map[int64]string, error) {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	in := strings.Join(parts, ",")
	fs, err := database.Select[File](ctx, db, "files", "state = 'present' AND id IN ("+in+")")
	if err != nil {
		return nil, nil, err
	}
	roots := map[int64]string{}
	rows, err := db.QueryContext(ctx, `SELECT v.id, lf.path FROM versions v JOIN library_folders lf ON lf.id = v.library_folder_id
		WHERE v.id IN (SELECT version_id FROM files WHERE id IN (`+in+`))`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var root string
		if rows.Scan(&id, &root) == nil {
			roots[id] = root
		}
	}
	return fs, roots, nil
}
