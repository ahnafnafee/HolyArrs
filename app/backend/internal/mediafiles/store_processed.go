package mediafiles

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// ProcessTarget is a File a plugin may change after import, with its Library
// folder and Title.
type ProcessTarget struct {
	File    File
	Folder  LibraryFolder
	TitleID int64
}

// ReadProcessTarget reads a present main File of a movie or an episode with
// its Library folder; sql.ErrNoRows when there is none.
func ReadProcessTarget(ctx context.Context, db database.Querier, fileID int64) (ProcessTarget, error) {
	var t ProcessTarget
	var folderID int64
	err := db.QueryRowContext(ctx, `SELECT v.library_folder_id, v.title_id FROM files f JOIN versions v ON v.id = f.version_id
		JOIN titles ti ON ti.id = v.title_id WHERE f.id = ? AND f.state = 'present' AND f.role = 'main' AND ti.kind IN ('movie', 'show')`,
		fileID).Scan(&folderID, &t.TitleID)
	if err != nil {
		return t, err
	}
	if err := database.Get(ctx, db, "files", fileID, &t.File); err != nil {
		return t, err
	}
	return t, database.Get(ctx, db, "library_folders", folderID, &t.Folder)
}

// ProcessedState is the last change a plugin made to a File after import:
// done, failed, or "" for none.
func ProcessedState(ctx context.Context, db database.Querier, fileID int64) (string, error) {
	var state string
	err := db.QueryRowContext(ctx, "SELECT state FROM processed_files WHERE file_id = ?", fileID).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return state, err
}

// SetProcessedTx records the last change a plugin made to a File, or why it
// could not.
func SetProcessedTx(ctx context.Context, tx *sql.Tx, fileID int64, state, plugin, reason string, at time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO processed_files (file_id, state, plugin, reason, at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (file_id) DO UPDATE SET state = excluded.state, plugin = excluded.plugin, reason = excluded.reason, at = excluded.at`,
		fileID, state, plugin, reason, database.FormatTime(at))
	return err
}

// HoldProcessedTx records the original of a changed File as held at rel, so
// it shows in Recently deleted like an upgrade's old copy, and returns its id.
func HoldProcessedTx(tx *sql.Tx, orig File, rel string, by database.Actor) (int64, error) {
	held := orig
	held.Meta = database.Meta{}
	held.RelativePath, held.State, held.Protected = rel, "replaced", false
	return database.Insert(tx, "files", &held, by)
}

// SlotsHoldingFile lists the Slots whose File is fileID.
func SlotsHoldingFile(ctx context.Context, db database.Lister, fileID int64) ([]int64, error) {
	rows, err := db.QueryContext(ctx, "SELECT id FROM slots WHERE file_id = ? ORDER BY id", fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// FilesInSlots lists the main Files of movies and episodes the Slots hold.
func FilesInSlots(ctx context.Context, db database.Lister, slotIDs []int64) ([]int64, error) {
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT s.file_id FROM slots s JOIN items i ON i.id = s.item_id
		WHERE s.id IN (SELECT value FROM json_each(?)) AND s.file_id IS NOT NULL AND i.kind IN ('movie', 'episode') ORDER BY s.file_id`, idsJSON(slotIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
