package mediafiles

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

const titleSlotsSQL = "SELECT id FROM slots WHERE item_id IN (SELECT id FROM items WHERE title_id = ?)"

// TitleSlotIDs lists a Title's Slots.
func TitleSlotIDs(ctx context.Context, q database.Lister, titleID int64) ([]int64, error) {
	return idList(ctx, q, titleSlotsSQL, titleID)
}

// TitleFileIDs lists a Title's main Files.
func TitleFileIDs(ctx context.Context, q database.Lister, titleID int64) ([]int64, error) {
	return idList(ctx, q, "SELECT id FROM files WHERE role = 'main' AND version_id IN (SELECT id FROM versions WHERE title_id = ?)", titleID)
}

// TitlePartIDs lists a Title's seasons or albums.
func TitlePartIDs(ctx context.Context, q database.Lister, titleID int64) ([]int64, error) {
	return idList(ctx, q, "SELECT id FROM parts WHERE title_id = ?", titleID)
}

// TitleAtWorkTx says whether one of the Title's Slots is being searched,
// downloaded or imported: what comes of it would land on whatever the Title
// is by then. With decisions, a finished download that waits for a person
// counts too.
func TitleAtWorkTx(ctx context.Context, tx *sql.Tx, titleID int64, decisions bool) (bool, error) {
	var busy bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM slots WHERE item_id IN (SELECT id FROM items WHERE title_id = ?)
		AND (state IN ('searching', 'chosen', 'downloading', 'stalled', 'importing') OR ? AND state = 'needs_a_decision' AND active_download_id IS NOT NULL))`,
		titleID, decisions).Scan(&busy)
	return busy, err
}

// OtherTitleWithID finds another Title of the kind, not deleted, that has
// one of ids; 0 when there is none.
func OtherTitleWithID(ctx context.Context, q database.Querier, kind string, titleID int64, ids map[string]string) (int64, error) {
	for _, k := range []string{"tmdb", "tvdb", "tvmaze", "imdb", "musicbrainz"} {
		if ids[k] == "" || kind == "movie" && k != "tmdb" {
			continue
		}
		var id int64
		// k comes only from the list above; written out, its index is used.
		err := q.QueryRowContext(ctx, "SELECT id FROM titles WHERE kind = ? AND state != 'removed' AND id != ? AND json_extract(source_ids, '$."+k+"') = ? LIMIT 1", kind, titleID, ids[k]).Scan(&id)
		if err == nil || !errors.Is(err, sql.ErrNoRows) {
			return id, err
		}
	}
	return 0, nil
}

// ForgetMatchTx lets a Title's rows go of the movie, show or artist it was
// matched to: Releases held or refused for it, the source's ids of its
// episodes and what an older app numbered them, its seasons' names and its collection. Files and choices stay.
// A Slot whose finished download waits for a person's decision keeps it.
func ForgetMatchTx(ctx context.Context, tx *sql.Tx, titleID int64, now time.Time, by database.Actor) error {
	at, who := database.FormatTime(now), actorJSON(by)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE slots SET held_release_id = NULL, chosen_release_id = NULL, next_try_at = NULL, active_download_id = NULL,
			last_reason = CASE WHEN state IN ('held', 'failed', 'rejected', 'needs_a_decision') THEN 'the match was changed' ELSE last_reason END,
			state = CASE WHEN state NOT IN ('held', 'failed', 'rejected', 'needs_a_decision') THEN state
				WHEN file_id IS NOT NULL THEN 'better_wanted' ELSE 'wanted' END, updated_at = ?, updated_by = ?
			WHERE id IN (` + titleSlotsSQL + `) AND NOT (state = 'needs_a_decision' AND active_download_id IS NOT NULL)`, []any{at, who, titleID}},
		{"UPDATE items SET source_ids = '{}', numbers = json_remove(numbers, '$.alias'), last_searched_at = NULL, runtime = CASE kind WHEN 'movie' THEN NULL ELSE runtime END WHERE title_id = ?", []any{titleID}},
		{"UPDATE parts SET name = CASE number WHEN 0 THEN 'Specials' ELSE 'Season ' || number END, other_names = '[]' WHERE title_id = ? AND kind = 'season' AND number IS NOT NULL", []any{titleID}},
		// Files left out because of how the other show is numbered are tried again.
		{`UPDATE files SET leftover_reason = NULL WHERE origin = 'found' AND leftover_reason IN ('` + ReasonNumberedOtherwise + `', 'seasons_differ')
			AND version_id IN (SELECT id FROM versions WHERE title_id = ?)`, []any{titleID}},
		{"UPDATE titles SET seasons_differ = 0 WHERE id = ?", []any{titleID}},
		{"DELETE FROM movie_collection_titles WHERE title_id = ?", []any{titleID}},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
			return err
		}
	}
	return nil
}

// FreeFilesTx turns the Title's linked main Files that pick chooses back
// into found notes with no reason, to be placed again by name and tags, and
// returns them. Nothing on disk changes.
func FreeFilesTx(ctx context.Context, tx *sql.Tx, titleID int64, pick func(File) bool, now time.Time, by database.Actor) ([]File, error) {
	fs, err := database.Select[File](ctx, tx, "files", `role = 'main' AND origin != 'found' AND state IN ('present', 'missing')
		AND version_id IN (SELECT id FROM versions WHERE title_id = ?)`, titleID)
	if err != nil {
		return nil, err
	}
	var freed []File
	for _, f := range fs {
		if !pick(f) {
			continue
		}
		if err := unlinkFileTx(ctx, tx, f.ID, "the match was changed", "", now, by); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE files SET leftover_reason = NULL WHERE id = ?", f.ID); err != nil {
			return nil, err
		}
		freed = append(freed, f)
	}
	return freed, nil
}

// SetMovieRuntimeTx sets the length of a movie's Item, in minutes.
func SetMovieRuntimeTx(ctx context.Context, tx *sql.Tx, titleID int64, minutes int) error {
	_, err := tx.ExecContext(ctx, "UPDATE items SET runtime = ? WHERE title_id = ? AND kind = 'movie'", minutes, titleID)
	return err
}

func idList(ctx context.Context, q database.Lister, query string, args ...any) ([]int64, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
