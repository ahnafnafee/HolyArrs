package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// FolderUse is the stored folder of one Version of a title still in the
// Library.
type FolderUse struct {
	VersionID, LibraryFolderID int64
	Folder                     string
}

// FolderStep is a show folder step of a rename, with what carrying it out
// needs: its Version, title and Library folder.
type FolderStep struct {
	FileID, VersionID, TitleID int64
	From, To, ToRel, OldRel    string
	Root                       string
}

// DoneFolderStep is a finished show folder step and its Library folder.
type DoneFolderStep struct {
	From, To, Root  string
	LibraryFolderID int64
}

// LiveVersionFolders lists every named folder of a Version of a title still
// in the Library.
func LiveVersionFolders(ctx context.Context, q database.Lister) ([]FolderUse, error) {
	rows, err := q.QueryContext(ctx, `SELECT v.id, v.library_folder_id, v.folder_name FROM versions v
		JOIN titles t ON t.id = v.title_id WHERE t.state != 'removed' AND v.folder_name != ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FolderUse
	for rows.Next() {
		var u FolderUse
		if err := rows.Scan(&u.VersionID, &u.LibraryFolderID, &u.Folder); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

const (
	ShowFoldersFoundBatchSQL = `SELECT version_id, relative_path, MIN(id) FROM files
		WHERE version_id IN (SELECT value FROM json_each(?)) AND state = 'present'
		AND origin NOT IN ('imported', 'adopted') GROUP BY version_id`
	ShowFoldersPendingBatchSQL = `SELECT f.version_id, COUNT(*)
		FROM rename_steps rs
		CROSS JOIN files f ON f.id = rs.file_id
		WHERE rs.state = 'pending' AND f.version_id IN (SELECT value FROM json_each(?))
		GROUP BY f.version_id`
)

// FolderBusy holds the per-Version show-folder blockers loaded in batch.
type FolderBusy struct {
	Found   string
	Pending int
}

// ShowFoldersBusyBatch loads found non-adopted files and pending rename_steps
// for a batch of Version IDs in two indexed queries.
func ShowFoldersBusyBatch(ctx context.Context, q database.Lister, versionIDs []int64) (map[int64]FolderBusy, error) {
	out := map[int64]FolderBusy{}
	if len(versionIDs) == 0 {
		return out, nil
	}
	raw, err := json.Marshal(versionIDs)
	if err != nil {
		return nil, err
	}
	arg := string(raw)
	rows, err := q.QueryContext(ctx, ShowFoldersFoundBatchSQL, arg)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var vid int64
		var first int64
		var rel string
		if err := rows.Scan(&vid, &rel, &first); err != nil {
			rows.Close()
			return nil, err
		}
		out[vid] = FolderBusy{Found: rel}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = q.QueryContext(ctx, ShowFoldersPendingBatchSQL, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var vid int64
		var pending int
		if err := rows.Scan(&vid, &pending); err != nil {
			return nil, err
		}
		cur := out[vid]
		cur.Pending = pending
		out[vid] = cur
	}
	return out, rows.Err()
}

// InsertFolderStep journals a show folder step; its error column holds the
// old folder until the step is done.
func InsertFolderStep(tx *sql.Tx, now string, jobID any, fileID int64, from, to, toRel, oldRel string) (int64, error) {
	res, err := tx.Exec(`INSERT INTO rename_steps (created_at, job_id, file_id, from_path, to_path, to_rel, state, part, error) VALUES (?, ?, ?, ?, ?, ?, 'pending', 'folder', ?)`,
		now, jobID, fileID, from, to, toRel, oldRel)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ReadFolderStep reads a show folder step with its Version and Library folder.
func ReadFolderStep(ctx context.Context, q database.Querier, stepID int64) (FolderStep, error) {
	var st FolderStep
	var old sql.NullString
	if err := q.QueryRowContext(ctx, "SELECT file_id, from_path, to_path, to_rel, error FROM rename_steps WHERE id = ?", stepID).
		Scan(&st.FileID, &st.From, &st.To, &st.ToRel, &old); err != nil {
		return st, err
	}
	st.OldRel = old.String
	err := q.QueryRowContext(ctx, `SELECT v.id, v.title_id, lf.path FROM files f JOIN versions v ON v.id = f.version_id
		JOIN library_folders lf ON lf.id = v.library_folder_id WHERE f.id = ?`, st.FileID).Scan(&st.VersionID, &st.TitleID, &st.Root)
	return st, err
}

// FileStepsOpenBefore counts the file and subtitle steps of a Version still
// pending ahead of step stepID.
func FileStepsOpenBefore(ctx context.Context, q database.Querier, stepID, versionID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM rename_steps WHERE state = 'pending' AND part != 'folder' AND id < ?
		AND file_id IN (SELECT id FROM files WHERE version_id = ?)`, stepID, versionID).Scan(&n)
	return n, err
}

// PresentMainPaths lists where a Version's present main files are.
func PresentMainPaths(ctx context.Context, q database.Lister, versionID int64) ([]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT relative_path FROM files WHERE version_id = ? AND role = 'main' AND state = 'present'", versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// MoveShowFolderRows points a Version's stored paths under oldRel at the new
// folder (files of every state and role) as moved gives each new path, runs
// more in the same transaction, sets its folder and marks the step done.
// moved returns false for a row that stays.
func MoveShowFolderRows(ctx context.Context, tx *sql.Tx, stepID, versionID int64, oldRel, toRel, now, by string, moved func(string) (string, bool), more func(*sql.Tx) error) error {
	if err := RewritePaths(ctx, tx, `SELECT id, relative_path FROM files WHERE version_id = ?`,
		"UPDATE files SET relative_path = ?, updated_at = '"+now+"' WHERE id = ?", versionID, moved); err != nil {
		return err
	}
	if err := more(tx); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE versions SET folder_name = ?, updated_at = ?, updated_by = ? WHERE id = ? AND folder_name = ?",
		toRel, now, by, versionID, oldRel); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE rename_steps SET state = 'done', error = NULL WHERE id = ?", stepID)
	return err
}

// RecentFolderSteps lists the show folder steps done since since, among the
// last 2000 steps (a key range, so it stays quick on a big library).
func RecentFolderSteps(ctx context.Context, q database.Lister, since string) ([]DoneFolderStep, error) {
	rows, err := q.QueryContext(ctx, `SELECT r.from_path, r.to_path, v.library_folder_id, lf.path FROM rename_steps r
		JOIN files f ON f.id = r.file_id JOIN versions v ON v.id = f.version_id JOIN library_folders lf ON lf.id = v.library_folder_id
		WHERE r.id > (SELECT COALESCE(MAX(id), 0) - 2000 FROM rename_steps) AND r.state = 'done' AND r.part = 'folder' AND r.created_at >= ?`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DoneFolderStep
	for rows.Next() {
		var st DoneFolderStep
		if err := rows.Scan(&st.From, &st.To, &st.LibraryFolderID, &st.Root); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// AnyVersionFolder says whether any Version in Library folder lfID uses
// folder, in any case.
func AnyVersionFolder(ctx context.Context, q database.Querier, lfID int64, folder string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM versions WHERE library_folder_id = ? AND lower(folder_name) = lower(?)", lfID, folder).Scan(&n)
	return n > 0, err
}

// RewritePaths points the rows q lists (id, path) at their new path, as
// moved gives it; rows it says stay are left alone.
func RewritePaths(ctx context.Context, tx *sql.Tx, q, update string, arg any, moved func(string) (string, bool)) error {
	rows, err := tx.QueryContext(ctx, q, arg)
	if err != nil {
		return err
	}
	type change struct {
		id int64
		to string
	}
	var cs []change
	for rows.Next() {
		var id int64
		var p string
		if err := rows.Scan(&id, &p); err != nil {
			rows.Close()
			return err
		}
		if np, ok := moved(p); ok {
			cs = append(cs, change{id, np})
		}
	}
	rows.Close()
	for _, c := range cs {
		if _, err := tx.ExecContext(ctx, update, c.to, c.id); err != nil {
			return err
		}
	}
	return nil
}
