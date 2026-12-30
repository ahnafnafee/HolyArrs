package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// UnkeptDeleted is what UnkeepDeletedTx switched off.
type UnkeptDeleted struct {
	TitleID int64
	Kind    string  // movie, show or artist
	Name    string  // the title's name
	Items   []int64 // the episodes or tracks switched off (shows and music)
	Version bool    // only the movie's Version whose file went was switched off
}

// UnkeepDeletedTx turns Keep up to date off for what a File gone from disk
// filled, as a person would by hand: the episodes it held, or its whole
// movie, and the Slots' own choices. A Slot still looking for a better copy stops looking. ok is false
// when the File filled nothing that was still kept up to date.
func UnkeepDeletedTx(ctx context.Context, tx *sql.Tx, fileID int64, now time.Time, by database.Actor) (UnkeptDeleted, bool, error) {
	var u UnkeptDeleted
	var titleKeep bool
	err := tx.QueryRowContext(ctx, `SELECT t.id, t.kind, t.name, t.keep_up_to_date FROM slots s JOIN items i ON i.id = s.item_id
		JOIN titles t ON t.id = i.title_id WHERE s.file_id = ? AND t.kind IN ('movie', 'show', 'artist') LIMIT 1`, fileID).Scan(&u.TitleID, &u.Kind, &u.Name, &titleKeep)
	if errors.Is(err, sql.ErrNoRows) {
		return u, false, nil
	}
	if err != nil {
		return u, false, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT s.item_id FROM slots s JOIN items i ON i.id = s.item_id
		WHERE s.file_id = ? AND i.keep_up_to_date = 1 ORDER BY s.item_id`, fileID)
	if err != nil {
		return u, false, err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return u, false, err
		}
		u.Items = append(u.Items, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return u, false, err
	}
	at, who := database.FormatTime(now), actorJSON(by)
	// A Slot's own choice (an episode wanted in one Version only) wins over
	// its Item's switch, so it is turned off as well.
	res, err := tx.ExecContext(ctx, "UPDATE slots SET keep_up_to_date = 0, updated_at = ?, updated_by = ? WHERE file_id = ? AND keep_up_to_date = 1", at, who, fileID)
	if err != nil {
		return u, false, err
	}
	own, _ := res.RowsAffected()
	// ownOnly ends when nothing but those Slots' own choices was on.
	ownOnly := func() (UnkeptDeleted, bool, error) {
		if own == 0 {
			return u, false, nil
		}
		u.Version = u.Kind == "movie"
		return u, true, stopLookingTx(ctx, tx, "SELECT id FROM slots WHERE state = 'better_wanted' AND file_id = ?", fileID, by)
	}
	// A movie's switch is the title's; it covers its items and Versions too,
	// as the title edit does. A show keeps one switch per episode.
	ids, _ := json.Marshal(u.Items)
	slotsOf, slotArg := "SELECT id FROM slots WHERE state = 'better_wanted' AND item_id IN (SELECT value FROM json_each(?))", any(string(ids))
	if u.Kind == "movie" {
		if !titleKeep && len(u.Items) == 0 {
			return ownOnly()
		}
		// A movie with another Version still on disk keeps its switch: only
		// the Version whose file went stops being kept up to date, so the
		// copies the owner still has are left alone.
		var other int
		err := tx.QueryRowContext(ctx, `SELECT count(*) FROM slots s JOIN items i ON i.id = s.item_id JOIN files f ON f.id = s.file_id
			WHERE i.title_id = ? AND s.file_id != ? AND f.role = 'main' AND f.state = 'present'`, u.TitleID, fileID).Scan(&other)
		if err != nil {
			return u, false, err
		}
		if other > 0 {
			res, err := tx.ExecContext(ctx, `UPDATE versions SET keep_up_to_date = 0, updated_at = ?, updated_by = ?
				WHERE keep_up_to_date = 1 AND id IN (SELECT version_id FROM slots WHERE file_id = ?)`, at, who, fileID)
			if err != nil {
				return u, false, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return ownOnly()
			}
			u.Version = true
			slotsOf, slotArg = "SELECT id FROM slots WHERE state = 'better_wanted' AND file_id = ?", fileID
		}
		for _, q := range []string{"UPDATE titles SET keep_up_to_date = 0, updated_at = ?, updated_by = ? WHERE id = ?",
			"UPDATE items SET keep_up_to_date = 0, updated_at = ?, updated_by = ? WHERE title_id = ?",
			"UPDATE versions SET keep_up_to_date = 0, updated_at = ?, updated_by = ? WHERE title_id = ?"} {
			if u.Version {
				break
			}
			if _, err := tx.ExecContext(ctx, q, at, who, u.TitleID); err != nil {
				return u, false, err
			}
		}
		if !u.Version {
			slotsOf, slotArg = "SELECT id FROM slots WHERE state = 'better_wanted' AND item_id IN (SELECT id FROM items WHERE title_id = ?)", u.TitleID
		}
		u.Items = nil
	} else {
		if len(u.Items) == 0 {
			return ownOnly()
		}
		if _, err := tx.ExecContext(ctx, "UPDATE items SET keep_up_to_date = 0, updated_at = ?, updated_by = ? WHERE id IN (SELECT value FROM json_each(?))",
			at, who, string(ids)); err != nil {
			return u, false, err
		}
	}
	if err := stopLookingTx(ctx, tx, slotsOf, slotArg, by); err != nil {
		return u, false, err
	}
	if own > 0 {
		if err := stopLookingTx(ctx, tx, "SELECT id FROM slots WHERE state = 'better_wanted' AND file_id = ?", fileID, by); err != nil {
			return u, false, err
		}
	}
	return u, true, nil
}

// stopLookingTx moves the Slots the query lists, all Better wanted, back In
// library: nothing looks for a better copy of a file deleted from disk.
func stopLookingTx(ctx context.Context, tx *sql.Tx, query string, arg any, by database.Actor) error {
	rows, err := tx.QueryContext(ctx, query, arg)
	if err != nil {
		return err
	}
	var slots []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		slots = append(slots, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range slots {
		if err := MoveSlotTx(tx, id, SlotInLibrary, "its file was deleted from disk, so Keep up to date was turned off", by); err != nil {
			return err
		}
	}
	return nil
}

// lookAgainFrom joins what decides whether a missing File's Slots may be
// wanted again; lookAgainKept and lookAgainBusy count the Slots kept up to
// date and those busy with a download or an import.
const lookAgainFrom = ` FROM slots s JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id JOIN versions v ON v.id = s.version_id `

var (
	lookAgainKept = `COALESCE(SUM(t.state = 'active' AND ` + SlotKeptSQL("i.keep_up_to_date = 1") + `), 0)`
	lookAgainBusy = `COALESCE(SUM(s.state NOT IN ('in_library', 'better_wanted')), 0)`
)

// LookAgainFiles are the main Files of a Library folder marked missing whose
// Slots LookAgainMissingTx would free.
func LookAgainFiles(ctx context.Context, db database.Lister, folderID int64) (map[int64]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT s.file_id`+lookAgainFrom+`WHERE s.file_id IN
		(SELECT f.id FROM files f JOIN versions w ON w.id = f.version_id
			WHERE w.library_folder_id = ? AND f.state = 'missing' AND f.protected = 0 AND f.role = 'main')
		GROUP BY s.file_id HAVING `+lookAgainKept+` > 0 AND `+lookAgainBusy+` = 0`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// LookAgainMissingTx frees the Slots of a File a rescan found gone from disk,
// so they are wanted again, as UnlinkMissingTx does: the File stays as a
// found note and can come back. It does so only when one of its Slots is
// kept up to date and none is busy with a download or an import; a
// protected copy is left alone. It reports whether it freed them.
func LookAgainMissingTx(ctx context.Context, tx *sql.Tx, fileID int64, now time.Time, by database.Actor) (bool, error) {
	var state string
	var protected bool
	if err := tx.QueryRowContext(ctx, "SELECT state, protected FROM files WHERE id = ?", fileID).Scan(&state, &protected); err != nil {
		return false, err
	}
	if state != "missing" || protected {
		return false, nil
	}
	var kept, busy int
	err := tx.QueryRowContext(ctx, `SELECT `+lookAgainKept+`, `+lookAgainBusy+lookAgainFrom+`WHERE s.file_id = ?`, fileID).Scan(&kept, &busy)
	if err != nil || kept == 0 || busy > 0 {
		return false, err
	}
	return true, unlinkFileTx(ctx, tx, fileID, "its file was deleted from disk, so it is wanted again", "missing_from_disk", now, by)
}
