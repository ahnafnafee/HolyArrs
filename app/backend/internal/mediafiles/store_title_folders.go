package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// scanFolders reads (library root, folder name, flat) rows into folder paths,
// each path once, in row order. A version in a flat Library folder (movies
// only) has no folder name and sits in the library root, so its folder is the
// root itself; any other version without a folder name is left out.
func scanFolders(rows *sql.Rows) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for rows.Next() {
		var root, folder string
		var flat bool
		if rows.Scan(&root, &folder, &flat) != nil || (folder == "" && !flat) {
			continue
		}
		dir := filepath.Join(root, folder)
		if !seen[dir] {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	return out, rows.Err()
}

// FlatRoots returns the cleaned paths of the flat movie Library folders. On a
// read error it returns what it has, so callers fall back to title folders.
func FlatRoots(ctx context.Context, db database.Lister) map[string]bool {
	return folderRoots(ctx, db, "SELECT path FROM library_folders WHERE flat = 1 AND stand_in = 0")
}

// LibraryRoots returns the cleaned paths of every Library folder, as
// FlatRoots does. A movie can lie loose in one that is not flat, too.
func LibraryRoots(ctx context.Context, db database.Lister) map[string]bool {
	return folderRoots(ctx, db, "SELECT path FROM library_folders WHERE stand_in = 0")
}

func folderRoots(ctx context.Context, db database.Lister, query string) map[string]bool {
	out := map[string]bool{}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		if rows.Scan(&p) == nil {
			out[filepath.Clean(p)] = true
		}
	}
	return out
}

// TitleFolders returns the folders of a title, one per version, main version
// first. A version in a flat Library folder has no folder name; its folder is
// the Library folder root. Any other version without a folder name is left out.
func TitleFolders(ctx context.Context, db database.Lister, titleID int64) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT lf.path, v.folder_name, lf.flat FROM versions v JOIN library_folders lf ON lf.id = v.library_folder_id
		WHERE v.title_id = ? AND lf.stand_in = 0 ORDER BY v.is_main DESC, v.id`, titleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanFolders(rows)
}

// SlotFolders returns the folders of the versions of a title that hold the
// given slots, as TitleFolders gives them.
func SlotFolders(ctx context.Context, db database.Lister, titleID int64, slotIDs []int64) ([]string, error) {
	if len(slotIDs) == 0 {
		return nil, nil
	}
	ids, err := json.Marshal(slotIDs)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT lf.path, v.folder_name, lf.flat FROM versions v JOIN library_folders lf ON lf.id = v.library_folder_id
		WHERE v.title_id = ? AND lf.stand_in = 0 AND v.id IN (SELECT s.version_id FROM slots s WHERE s.id IN (SELECT value FROM json_each(?)))
		ORDER BY v.is_main DESC, v.id`, titleID, string(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanFolders(rows)
}

// FolderSourceTags lists, for each title, every copy (Version) with the tags
// of its Library folder when that folder asks only tagged Sources; a copy in
// any other folder has no tags. titleID 0 reads every title. While no folder
// asks only tagged Sources the list is empty and no copy is read.
func FolderSourceTags(ctx context.Context, db database.Lister, titleID int64) (map[int64]map[int64][]string, error) {
	some, err := db.QueryContext(ctx, "SELECT 1 FROM library_folders WHERE only_tagged_sources = 1 LIMIT 1")
	if err != nil {
		return nil, err
	}
	on := some.Next()
	if err := some.Close(); err != nil || !on {
		return map[int64]map[int64][]string{}, err
	}
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT v.title_id, v.id, t.value FROM versions v
		LEFT JOIN library_folders lf ON lf.id = v.library_folder_id AND lf.only_tagged_sources = 1
		LEFT JOIN json_each(lf.new_title_tags) t ON t.type = 'text'
		WHERE ? = 0 OR v.title_id = ?`, titleID, titleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]map[int64][]string{}
	for rows.Next() {
		var title, version int64
		var tag sql.NullString
		if err := rows.Scan(&title, &version, &tag); err != nil {
			return nil, err
		}
		if out[title] == nil {
			out[title] = map[int64][]string{}
		}
		out[title][version] = out[title][version]
		if tag.Valid {
			out[title][version] = append(out[title][version], tag.String)
		}
	}
	return out, rows.Err()
}

// TitleKind returns the kind of a title ("" when there is none).
func TitleKind(ctx context.Context, db database.Querier, titleID int64) string {
	var kind string
	_ = db.QueryRowContext(ctx, "SELECT kind FROM titles WHERE id = ?", titleID).Scan(&kind)
	return kind
}

// MainFolder returns a title's kind, the root of its main version's library
// folder and that version's folder name. It fails when the title has no main
// version.
func MainFolder(ctx context.Context, db database.Querier, titleID int64) (kind, root, folder string, err error) {
	err = db.QueryRowContext(ctx, `SELECT t.kind, lf.path, v.folder_name FROM titles t JOIN versions v ON v.title_id = t.id AND v.is_main = 1
		JOIN library_folders lf ON lf.id = v.library_folder_id WHERE t.id = ?`, titleID).Scan(&kind, &root, &folder)
	return kind, root, folder, err
}

// SlotPath returns the library-relative path of the file a slot holds.
func SlotPath(ctx context.Context, db database.Querier, slotID int64) (string, error) {
	var rel string
	err := db.QueryRowContext(ctx, "SELECT f.relative_path FROM slots s JOIN files f ON f.id = s.file_id WHERE s.id = ?", slotID).Scan(&rel)
	return rel, err
}

// TitleInFolder says whether a version of the title lives in folder under
// the library folder root.
func TitleInFolder(ctx context.Context, db database.Querier, titleID int64, root, folder string) bool {
	var id int64
	_ = db.QueryRowContext(ctx, `SELECT v.title_id FROM versions v JOIN library_folders f ON f.id = v.library_folder_id
		WHERE v.title_id = ? AND f.path = ? AND v.folder_name = ?`, titleID, root, folder).Scan(&id)
	return id != 0
}

// FilePath is the full path of a present media file, by its id.
func FilePath(ctx context.Context, db database.Querier, fileID int64) (string, error) {
	var root, rel string
	err := db.QueryRowContext(ctx, `SELECT lf.path, f.relative_path FROM files f JOIN versions v ON v.id = f.version_id
		JOIN library_folders lf ON lf.id = v.library_folder_id WHERE f.id = ? AND f.state = 'present'`, fileID).Scan(&root, &rel)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.FromSlash(rel)), nil
}

// TitleArtwork reads a title's artwork entries; sql.ErrNoRows for no title.
func TitleArtwork(ctx context.Context, db database.Querier, titleID int64) ([]string, error) {
	var raw sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT artwork FROM titles WHERE id = ?", titleID).Scan(&raw); err != nil {
		return nil, err
	}
	var out []string
	_ = json.Unmarshal([]byte(raw.String), &out)
	return out, nil
}

// SetTitleArtwork writes a title's artwork entries (JSON) with who and when.
func SetTitleArtwork(ctx context.Context, tx *sql.Tx, titleID int64, art, now, by string) error {
	_, err := tx.ExecContext(ctx, "UPDATE titles SET artwork = ?, updated_at = ?, updated_by = ? WHERE id = ?", art, now, by, titleID)
	return err
}

// TitleImageLinks reads a title's stored backdrop and poster address.
func TitleImageLinks(ctx context.Context, q database.Querier, titleID int64) (backdrop, poster string, err error) {
	err = q.QueryRowContext(ctx, "SELECT backdrop, poster_url FROM titles WHERE id = ?", titleID).Scan(&backdrop, &poster)
	return backdrop, poster, err
}

// SetTitleBackdrop stores a title's backdrop link.
func SetTitleBackdrop(ctx context.Context, tx *sql.Tx, titleID int64, link, now, actor string) error {
	_, err := tx.ExecContext(ctx, "UPDATE titles SET backdrop = ?, updated_at = ?, updated_by = ? WHERE id = ?", link, now, actor, titleID)
	return err
}

// ShownPicture is a stored picture and the title showing it.
type ShownPicture struct {
	Kind        string // the title's kind
	Slot        string // poster, backdrop or logo
	PosterURL   string
	MusicBrainz string
}

// TitleShowingPicture finds a title that shows a stored picture: name is its
// cache name (a poster), link its local address (a backdrop or logo).
func TitleShowingPicture(ctx context.Context, q database.Querier, name, link string) (p ShownPicture, ok bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT kind, poster_url, COALESCE(json_extract(source_ids, '$.musicbrainz'), ''),
		CASE ?2 WHEN backdrop THEN 'backdrop' WHEN logo THEN 'logo' ELSE 'poster' END
		FROM titles WHERE state != 'removed' AND (instr(artwork, ?1) > 0 OR backdrop = ?2 OR logo = ?2) LIMIT 1`,
		`"poster:`+name+`"`, link).Scan(&p.Kind, &p.PosterURL, &p.MusicBrainz, &p.Slot)
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, nil
	}
	return p, err == nil, err
}
