package migrate

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// emptyMain finds the main Version of a title that is in the Library with
// no files of its own yet (added while the import ran, by a request, a list
// sync or downloads auto-add), when the old app's folder for it is on disk
// in a Library folder here. It returns the Version and that Library folder,
// or 0 when the title has any file, so a title with a file of its own is
// never pointed elsewhere (#1884).
func (r *run) emptyMain(id int64, t *TitlePlan) (vid, lfID int64) {
	if t.Folder == "" || !filepath.IsLocal(t.Folder) || strings.ContainsAny(t.Folder, `/\`) {
		return 0, 0
	}
	if r.id(`SELECT count(*) FROM files f JOIN versions v ON v.id = f.version_id
		WHERE v.title_id = ? AND f.state = 'present' AND f.role = 'main'`, id) != 0 {
		return 0, 0
	}
	vid = r.id("SELECT id FROM versions WHERE title_id = ? AND is_main = 1 AND four_k = 0 AND shared_folder = 0 ORDER BY id LIMIT 1", id)
	lfID = r.folderAt(filepath.Clean(filepath.FromSlash(t.Library)))
	if vid == 0 || lfID == 0 {
		return 0, 0
	}
	var v mediafiles.Version
	var lf mediafiles.LibraryFolder
	db := r.m.Store.Read()
	if database.Get(r.ctx, db, "versions", vid, &v) != nil || database.Get(r.ctx, db, "library_folders", lfID, &lf) != nil || lf.Kind != t.Kind {
		return 0, 0
	}
	// Another Library folder (a request's or auto-add's default, maybe on
	// another drive): only a Version with no file rows at all is moved, so
	// nothing it knew of is left behind.
	if v.LibraryFolderID != lfID && r.id("SELECT count(*) FROM files WHERE version_id = ?", vid) != 0 {
		return 0, 0
	}
	if fi, err := os.Stat(filepath.Join(filepath.Clean(lf.Path), t.Folder)); err != nil || !fi.IsDir() {
		return 0, 0
	}
	return vid, lfID
}

// linkEmpty points the empty Version at the old app's folder and scans it.
// Nothing on disk is moved, renamed or deleted. A refusal puts the Version
// back where it was and reports false.
func (r *run) linkEmpty(id, vid, lfID int64, t *TitlePlan) bool {
	var was int64
	_ = r.m.Store.Read().QueryRowContext(r.ctx, "SELECT library_folder_id FROM versions WHERE id = ?", vid).Scan(&was)
	set := func(to int64) error {
		return r.m.Store.Write(r.ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE versions SET library_folder_id = ? WHERE id = ?", to, vid)
			return err
		})
	}
	if was != lfID && set(lfID) != nil {
		return false
	}
	if _, err := r.m.Library.RelinkFolder(r.ctx, id, vid, t.Folder, r.by); err != nil {
		if was != lfID {
			_ = set(was)
		}
		return false
	}
	return true
}

// fourKOwnFolder reports whether a merged movie's 4K copy is in a folder of
// its own, so linking the main copy's folder never takes the 4K file too.
func fourKOwnFolder(t *TitlePlan) bool {
	fk := t.FourK
	if fk == nil || fk.Unresolved != "" {
		return false
	}
	lib, fkLib := filepath.FromSlash(t.Library), filepath.FromSlash(fk.Library)
	return claimKey(lib, t.Folder) != claimKey(fkLib, fk.Folder) && !sameFolder(filepath.Join(lib, t.Folder), filepath.Join(fkLib, fk.Folder))
}
