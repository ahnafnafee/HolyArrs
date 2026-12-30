package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// Leftover is a present video of a title that fills no listed episode:
// a found note, or a file linked only to episodes the source no longer
// lists. DroppedSeason is the old season of such episodes (-1 for a note).
type Leftover struct {
	File          File
	DroppedSeason int
}

// FillsListed is the SQL that says a Slot of a listed item points at a File;
// file is the files table's name in the query. Only the Slot's own link
// counts: the slot_ids kept on a File can name Slots another file fills.
func FillsListed(file string) string {
	return `EXISTS (SELECT 1 FROM slots fs JOIN items fi ON fi.id = fs.item_id WHERE fs.file_id = ` + file + `.id AND fi.dropped_at IS NULL)`
}

// FileFillsListed says a Slot of a listed item points at the File, so it is
// no leftover whatever its origin says.
func FileFillsListed(ctx context.Context, q database.Querier, fileID int64) (bool, error) {
	var fills bool
	err := q.QueryRowContext(ctx, `SELECT `+FillsListed("files")+` FROM files WHERE id = ?`, fileID).Scan(&fills)
	return fills, err
}

// AdoptFilledNotesTx makes the found notes of a Library folder (of one title,
// or titleID 0 for all) that fill a listed item adopted Files holding the Slots
// that point at them, so they can be renamed and deleted like any other copy.
func AdoptFilledNotesTx(ctx context.Context, tx *sql.Tx, libraryFolderID, titleID int64, now time.Time, by database.Actor) error {
	_, err := tx.ExecContext(ctx, `UPDATE files SET origin = 'adopted', leftover_reason = NULL, leftover_dismissed = 0,
		slot_ids = (SELECT json_group_array(id) FROM slots WHERE file_id = files.id), updated_at = ?, updated_by = ?
		WHERE origin = 'found' AND state = 'present' AND role = 'main'
		AND version_id IN (SELECT id FROM versions WHERE library_folder_id = ? AND (? = 0 OR title_id = ?)) AND `+FillsListed("files"),
		database.FormatTime(now), actorJSON(by), libraryFolderID, titleID, titleID)
	return err
}

// TitleLeftovers lists a title's leftovers, by path.
func TitleLeftovers(ctx context.Context, q database.Lister, titleID int64) ([]Leftover, error) {
	fs, err := database.Select[File](ctx, q, "files", `state = 'present' AND role = 'main'
		AND version_id IN (SELECT id FROM versions WHERE title_id = ?)
		AND (origin = 'found' OR EXISTS (SELECT 1 FROM slots s WHERE s.file_id = files.id))
		AND NOT `+FillsListed("files")+` ORDER BY relative_path`, titleID)
	if err != nil {
		return nil, err
	}
	out := make([]Leftover, 0, len(fs))
	for _, f := range fs {
		l := Leftover{File: f, DroppedSeason: -1}
		if f.Origin != "found" {
			rows, err := q.QueryContext(ctx, `SELECT coalesce(min(json_extract(i.numbers, '$.season')), -1) FROM slots s JOIN items i ON i.id = s.item_id WHERE s.file_id = ?`, f.ID)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				_ = rows.Scan(&l.DroppedSeason)
			}
			_ = rows.Close()
		}
		out = append(out, l)
	}
	return out, nil
}

// EpisodeSlot is the Slot of one episode in a Version, and whether the
// source still lists the episode.
type EpisodeSlot struct {
	Slot    Slot
	Dropped bool
}

// ErrNotThisVersion says an episode is not one of the Version's.
var ErrNotThisVersion = errors.New("the episode is not one of this title's")

// EpisodeSlotTx reads the Slot of episode itemID in the Version.
func EpisodeSlotTx(ctx context.Context, tx *sql.Tx, versionID, itemID int64) (EpisodeSlot, error) {
	var es EpisodeSlot
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT s.id, i.dropped_at IS NOT NULL FROM slots s JOIN items i ON i.id = s.item_id
		WHERE s.version_id = ? AND s.item_id = ? AND i.kind IN ('episode', 'track')`, versionID, itemID).Scan(&id, &es.Dropped)
	if errors.Is(err, sql.ErrNoRows) {
		return es, ErrNotThisVersion
	}
	if err != nil {
		return es, err
	}
	return es, database.Get(ctx, tx, "slots", id, &es.Slot)
}

// LinkFileInPlaceTx makes a File fill slotIDs where it lies: the Slots it
// held before are let go, a dropped episode nothing holds any more is
// removed (holding is the SQL that says a Slot holds its episode), and
// the File stops being a leftover.
func LinkFileInPlaceTx(ctx context.Context, tx *sql.Tx, fileID int64, slotIDs []int64, goodEnough bool, state SlotState, why, holding string, now time.Time, by database.Actor) error {
	at := database.FormatTime(now)
	olds, err := slotItems(ctx, tx, fileID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE slots SET file_id = NULL, good_enough = 0, state = 'wanted', updated_at = ?, updated_by = ? WHERE file_id = ?`, at, actorJSON(by), fileID); err != nil {
		return err
	}
	ids, _ := json.Marshal(slotIDs)
	if _, err := tx.ExecContext(ctx, `UPDATE files SET slot_ids = json(?), origin = 'adopted', leftover_reason = NULL, leftover_dismissed = 0, updated_at = ?, updated_by = ? WHERE id = ?`,
		string(ids), at, actorJSON(by), fileID); err != nil {
		return err
	}
	for _, sid := range slotIDs {
		if _, err := tx.ExecContext(ctx, `UPDATE slots SET file_id = ?, good_enough = ?, state = ?, last_reason = ?, held_release_id = NULL, updated_at = ?, updated_by = ? WHERE id = ? AND state != 'removed'`,
			fileID, goodEnough, string(state), why, at, actorJSON(by), sid); err != nil {
			return err
		}
	}
	for _, it := range olds {
		if _, err := tx.ExecContext(ctx, `DELETE FROM items WHERE id = ? AND dropped_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM slots WHERE item_id = items.id AND (`+holding+`))`, it); err != nil {
			return err
		}
	}
	return nil
}

// SetFileQualityTx writes the Quality a File's name and facts give.
func SetFileQualityTx(ctx context.Context, tx *sql.Tx, fileID int64, q Quality) error {
	raw, err := json.Marshal(q)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE files SET quality = json(?) WHERE id = ?`, string(raw), fileID)
	return err
}

// UnlinkFileTx turns a File back into a found note with the reason: the
// Slots it filled are empty again. Nothing on disk changes.
func UnlinkFileTx(ctx context.Context, tx *sql.Tx, fileID int64, reason string, now time.Time, by database.Actor) error {
	return unlinkFileTx(ctx, tx, fileID, "file matched by hand elsewhere", reason, now, by)
}

// unlinkFileTx is UnlinkFileTx with the reason the freed Slots show.
func unlinkFileTx(ctx context.Context, tx *sql.Tx, fileID int64, slotReason, reason string, now time.Time, by database.Actor) error {
	at := database.FormatTime(now)
	if _, err := tx.ExecContext(ctx, `UPDATE slots SET file_id = NULL, good_enough = 0, state = 'wanted', last_reason = ?, updated_at = ?, updated_by = ? WHERE file_id = ?`,
		slotReason, at, actorJSON(by), fileID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE files SET slot_ids = '[]', origin = 'found', leftover_reason = ?, updated_at = ?, updated_by = ? WHERE id = ?`, reason, at, actorJSON(by), fileID)
	return err
}

// UnlinkMissingTx turns a File marked missing, and not protected, back into
// a found note so its Slots are free for a new copy; the row stays so
// the file can come back. It reports whether it freed the Slots.
func UnlinkMissingTx(ctx context.Context, tx *sql.Tx, fileID int64, now time.Time, by database.Actor) (bool, error) {
	var state string
	var protected bool
	if err := tx.QueryRowContext(ctx, "SELECT state, protected FROM files WHERE id = ?", fileID).Scan(&state, &protected); err != nil {
		return false, err
	}
	if state != "missing" || protected {
		return false, nil
	}
	return true, UnlinkFileTx(ctx, tx, fileID, "missing_from_disk", now, by)
}

// UnlinkVersionFilesTx turns every main File of the Version that fills a
// Slot, but keep, into a found note with the reason.
func UnlinkVersionFilesTx(ctx context.Context, tx *sql.Tx, versionID, keep int64, reason string, now time.Time, by database.Actor) error {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT f.id FROM files f JOIN slots s ON s.file_id = f.id WHERE f.version_id = ? AND f.id != ? AND f.role = 'main'`, versionID, keep)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	_ = rows.Close()
	for _, id := range ids {
		if err := UnlinkFileTx(ctx, tx, id, reason, now, by); err != nil {
			return err
		}
	}
	return nil
}

// ReasonNumberedOtherwise is the leftover reason of a file whose season is
// numbered another way here than in its name: a rescan never links it.
const ReasonNumberedOtherwise = "season_numbered_otherwise"

// SetLeftoverReason stores why a found File fills no episode.
func SetLeftoverReason(ctx context.Context, q database.Execer, fileID int64, reason string) error {
	_, err := q.ExecContext(ctx, `UPDATE files SET leftover_reason = ? WHERE id = ? AND origin = 'found' AND leftover_reason IS NOT ?`, reason, fileID, reason)
	return err
}

// SetLeftoverDismissed marks a leftover as left alone, or not.
func SetLeftoverDismissed(ctx context.Context, q database.Execer, fileID int64, dismissed bool) error {
	_, err := q.ExecContext(ctx, `UPDATE files SET leftover_dismissed = ? WHERE id = ?`, dismissed, fileID)
	return err
}

func slotItems(ctx context.Context, tx *sql.Tx, fileID int64) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT item_id FROM slots WHERE file_id = ?`, fileID)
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

// SeasonsDiffer is the title's mark for seasons the old app numbers
// differently: 0 none, 1 its files wait to be placed, 2 they have been
// placed (or left alone). While it is not 0 no episode is ever guessed
// from the numbers in a file name by hand.
func SeasonsDiffer(ctx context.Context, q database.Querier, titleID int64) int {
	var differ int
	_ = q.QueryRowContext(ctx, `SELECT seasons_differ FROM titles WHERE id = ?`, titleID).Scan(&differ)
	return differ
}

// EndSeasonsWaitTx moves the mark from waiting to placed once no file of
// the title still waits for it (each was matched or left alone).
func EndSeasonsWaitTx(ctx context.Context, tx *sql.Tx, titleID int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE titles SET seasons_differ = 2 WHERE id = ? AND seasons_differ = 1 AND NOT EXISTS (
		SELECT 1 FROM files f JOIN versions v ON v.id = f.version_id WHERE v.title_id = ? AND f.origin = 'found' AND f.state = 'present'
		AND f.leftover_reason = 'seasons_differ' AND f.leftover_dismissed = 0)`, titleID, titleID)
	return err
}

// MarkSeasonsDifferTx marks a title whose files wait because the old app
// numbers its seasons differently.
func MarkSeasonsDifferTx(ctx context.Context, tx *sql.Tx, titleID int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE titles SET seasons_differ = 1 WHERE id = ?`, titleID)
	return err
}

// FoundNote is a found file of a version with its leftover reason.
type FoundNote struct {
	ID     int64
	Path   string
	Reason string
}

// FoundNotes lists the present found files of a version.
func FoundNotes(ctx context.Context, q *sql.DB, versionID int64) ([]FoundNote, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, relative_path, coalesce(leftover_reason, '') FROM files WHERE version_id = ? AND origin = 'found' AND state = 'present'`, versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FoundNote
	for rows.Next() {
		var n FoundNote
		if err := rows.Scan(&n.ID, &n.Path, &n.Reason); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// LeftoverShow is a show Version with a leftover file, and the show's episode
// order to read the file's name in.
type LeftoverShow struct {
	VersionID, TitleID int64
	Order              string
}

// ShowsWithLeftovers lists the kept, active show Versions outside look-only
// folders that have a leftover file and a Slot with no file in one of
// states: the only ones whose episodes a leftover can hold back from a
// search. A titleID or folder other than 0
// narrows it to that Title or Library folder.
func ShowsWithLeftovers(ctx context.Context, q database.Lister, states []string, titleID, folder int64) ([]LeftoverShow, error) {
	args := []any{titleID, titleID, folder, folder}
	for _, st := range states {
		args = append(args, st)
	}
	rows, err := q.QueryContext(ctx, `SELECT v.id, v.title_id, COALESCE(t.episode_order, 'aired') FROM versions v JOIN titles t ON t.id = v.title_id
		WHERE t.kind = 'show' AND t.keep_up_to_date = 1 AND t.state = 'active' AND NOT `+LookOnlySQL+`
		AND (? = 0 OR t.id = ?) AND (? = 0 OR v.library_folder_id = ?)
		AND EXISTS (SELECT 1 FROM slots s WHERE s.version_id = v.id AND s.file_id IS NULL AND s.state IN (`+strings.TrimSuffix(strings.Repeat("?, ", len(states)), ", ")+`))
		AND EXISTS (SELECT 1 FROM files f WHERE f.version_id = v.id AND `+LeftoverFilesSQL+` AND json_array_length(f.slot_ids) = 0)
		ORDER BY v.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LeftoverShow
	for rows.Next() {
		var l LeftoverShow
		if err := rows.Scan(&l.VersionID, &l.TitleID, &l.Order); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
