package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// titlesByID reads the Titles with these ids in one go.
func titlesByID(ctx context.Context, db *sql.DB, ids []int64) ([]Title, error) {
	raw, _ := json.Marshal(ids)
	return database.Select[Title](ctx, db, "titles", "id IN (SELECT value FROM json_each(?))", string(raw))
}

// EmptySlotIDs returns the Slot ids of a Version that are still open to receive a file.
func EmptySlotIDs(ctx context.Context, db *sql.DB, versionID int64) (map[int64]bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT id FROM slots WHERE version_id = ? AND file_id IS NULL AND state != 'removed'", versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	empty := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		empty[id] = true
	}
	return empty, rows.Err()
}

// KnownPaths returns the paths a Version already has a File row for, other than gone ones.
func KnownPaths(ctx context.Context, db *sql.DB, versionID int64) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT relative_path FROM files WHERE version_id = ? AND state != 'gone'", versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[string]bool{}
	for rows.Next() {
		var rel string
		if err := rows.Scan(&rel); err != nil {
			return nil, err
		}
		known[rel] = true
	}
	return known, rows.Err()
}

// MainFilesOf reads the Versions of these Titles, every Library folder and
// the present main Files of those Versions in id order, three reads in all.
func MainFilesOf(ctx context.Context, q database.Lister, titleIDs []int64) ([]Version, []LibraryFolder, []File, error) {
	raw, _ := json.Marshal(titleIDs)
	vs, err := database.Select[Version](ctx, q, "versions", "title_id IN (SELECT value FROM json_each(?))", string(raw))
	if err != nil {
		return nil, nil, nil, err
	}
	lfs, err := database.Select[LibraryFolder](ctx, q, "library_folders", "1=1")
	if err != nil {
		return nil, nil, nil, err
	}
	files, err := database.Select[File](ctx, q, "files",
		"state = 'present' AND role = 'main' AND version_id IN (SELECT id FROM versions WHERE title_id IN (SELECT value FROM json_each(?))) ORDER BY id", string(raw))
	return vs, lfs, files, err
}

// SlotItemsOf reads the Item behind each given Slot id in two queries instead
// of two per slot. Missing slots are omitted from the returned map.
func SlotItemsOf(ctx context.Context, q database.Lister, slotIDs []int64) (map[int64]Item, error) {
	out := map[int64]Item{}
	if len(slotIDs) == 0 {
		return out, nil
	}
	rawSlots, err := json.Marshal(slotIDs)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, "SELECT id, item_id FROM slots WHERE id IN (SELECT value FROM json_each(?))", string(rawSlots))
	if err != nil {
		return nil, err
	}
	slotToItem := make(map[int64]int64, len(slotIDs))
	seenItem := map[int64]bool{}
	var itemIDs []int64
	for rows.Next() {
		var sid, iid int64
		if err := rows.Scan(&sid, &iid); err != nil {
			rows.Close()
			return nil, err
		}
		slotToItem[sid] = iid
		if !seenItem[iid] {
			seenItem[iid] = true
			itemIDs = append(itemIDs, iid)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(itemIDs) == 0 {
		return out, nil
	}
	rawItems, err := json.Marshal(itemIDs)
	if err != nil {
		return nil, err
	}
	items, err := database.Select[Item](ctx, q, "items", "id IN (SELECT value FROM json_each(?))", string(rawItems))
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]Item, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	for sid, iid := range slotToItem {
		if it, ok := byID[iid]; ok {
			out[sid] = it
		}
	}
	return out, nil
}

// FolderRescanFiles returns the present and missing Files belonging to active
// Titles in libraryFolderID, ordered by id.
func FolderRescanFiles(ctx context.Context, q database.Lister, libraryFolderID int64) ([]File, error) {
	return database.Select[File](ctx, q, "files", `state IN ('present', 'missing') AND version_id IN
		(SELECT v.id FROM versions v JOIN titles t ON t.id = v.title_id WHERE v.library_folder_id = ? AND t.state != 'removed') ORDER BY id`, libraryFolderID)
}

// FolderRescanVersions returns the Versions belonging to active Titles in
// libraryFolderID, ordered by id.
func FolderRescanVersions(ctx context.Context, q database.Lister, libraryFolderID int64) ([]Version, error) {
	return database.Select[Version](ctx, q, "versions",
		"library_folder_id = ? AND title_id IN (SELECT id FROM titles WHERE state != 'removed') ORDER BY id", libraryFolderID)
}

// VersionRescanFiles returns the present and missing Files for versionID.
func VersionRescanFiles(ctx context.Context, q database.Lister, versionID int64) ([]File, error) {
	return database.Select[File](ctx, q, "files", "version_id = ? AND state IN ('present', 'missing')", versionID)
}

// VersionFilePlaces lists where the present and missing Files of versionID
// belong and how big they are.
func VersionFilePlaces(ctx context.Context, q database.Querier, versionID int64) ([]KnownFile, error) {
	var raw string
	if err := q.QueryRowContext(ctx, `SELECT json_group_array(json_object('Path', relative_path, 'Size', size)) FROM
		(SELECT relative_path, size FROM files WHERE version_id = ? AND state IN ('present', 'missing') ORDER BY id)`, versionID).Scan(&raw); err != nil {
		return nil, err
	}
	var out []KnownFile
	err := json.Unmarshal([]byte(raw), &out)
	return out, err
}
