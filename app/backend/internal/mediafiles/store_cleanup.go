package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// CleanupCandidate is a movie or show with present files, as clean-up rules
// judge it.
type CleanupCandidate struct {
	ID        int64
	Kind      string
	Name      string
	Year      int
	Rating    string
	Bytes     int64
	AddedAt   time.Time
	Keep      bool
	Protected bool
	// Folders are the Library folders its present files live in.
	Folders []int64
	// Episodes are a show's season and episode numbers that have a file.
	Episodes [][2]int
}

// ErrNoTitle says the title does not exist or was deleted.
var ErrNoTitle = errors.New("no such title in the Library")

// CleanupCandidates lists every movie and show in the Library with present
// files, biggest first, with what clean-up rules need to judge each.
func CleanupCandidates(ctx context.Context, db database.Lister) ([]CleanupCandidate, error) {
	rows, err := db.QueryContext(ctx, `SELECT t.id, t.kind, t.name, COALESCE(t.year, 0), t.rating, t.created_at, t.keep,
		SUM(f.size), MAX(f.protected), group_concat(DISTINCT v.library_folder_id)
		FROM titles t JOIN versions v ON v.title_id = t.id JOIN files f ON f.version_id = v.id AND f.state = 'present'
		WHERE t.kind IN ('movie', 'show') AND t.state != 'removed'
		GROUP BY t.id ORDER BY SUM(f.size) DESC, t.id`)
	if err != nil {
		return nil, err
	}
	out := []CleanupCandidate{}
	at := map[int64]int{}
	for rows.Next() {
		var c CleanupCandidate
		var added string
		var folders sql.NullString
		if err := rows.Scan(&c.ID, &c.Kind, &c.Name, &c.Year, &c.Rating, &added, &c.Keep, &c.Bytes, &c.Protected, &folders); err != nil {
			rows.Close()
			return nil, err
		}
		c.AddedAt, _ = time.Parse(time.RFC3339Nano, added)
		c.Folders = splitIDs(folders.String)
		at[c.ID] = len(out)
		out = append(out, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	eps, err := db.QueryContext(ctx, `SELECT DISTINCT i.title_id, COALESCE(json_extract(i.numbers, '$.season'), 0), COALESCE(json_extract(i.numbers, '$.episode'), 0)
		FROM slots s JOIN items i ON i.id = s.item_id JOIN files f ON f.id = s.file_id AND f.state = 'present'
		WHERE i.kind = 'episode' AND COALESCE(json_extract(i.numbers, '$.season'), 0) > 0`)
	if err != nil {
		return nil, err
	}
	defer eps.Close()
	for eps.Next() {
		var title int64
		var se [2]int
		if err := eps.Scan(&title, &se[0], &se[1]); err != nil {
			return nil, err
		}
		if i, ok := at[title]; ok {
			out[i].Episodes = append(out[i].Episodes, se)
		}
	}
	return out, eps.Err()
}

// FolderTitleCounts is how many movies and shows have present files in
// each Library folder.
func FolderTitleCounts(ctx context.Context, db database.Lister) (map[int64]int, error) {
	rows, err := db.QueryContext(ctx, `SELECT v.library_folder_id, count(DISTINCT t.id)
		FROM titles t JOIN versions v ON v.title_id = t.id JOIN files f ON f.version_id = v.id AND f.state = 'present'
		WHERE t.kind IN ('movie', 'show') AND t.state != 'removed' GROUP BY v.library_folder_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// TitleKeep says whether a title carries the Keep mark.
func TitleKeep(ctx context.Context, db database.Querier, id int64) (bool, error) {
	var keep bool
	err := db.QueryRowContext(ctx, "SELECT keep FROM titles WHERE id = ? AND state != 'removed'", id).Scan(&keep)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNoTitle
	}
	return keep, err
}

// SetTitleKeep sets or clears the Keep mark of a movie or show.
func SetTitleKeep(ctx context.Context, tx *sql.Tx, id int64, keep bool, by database.Actor) error {
	res, err := tx.ExecContext(ctx, "UPDATE titles SET keep = ?, updated_at = ?, updated_by = ? WHERE id = ? AND kind IN ('movie', 'show') AND state != 'removed'",
		keep, database.FormatTime(time.Now().UTC()), actorJSON(by), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoTitle
	}
	return nil
}

// TitleBriefs is the kind, name, year and rating of each title asked for
// that is still in the Library.
func TitleBriefs(ctx context.Context, db database.Lister, ids []int64) (map[int64]CleanupCandidate, error) {
	out := map[int64]CleanupCandidate{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT t.id, t.kind, t.name, COALESCE(t.year, 0), t.rating FROM titles t
		WHERE t.state != 'removed' AND t.id IN (SELECT value FROM json_each(?))`, idsJSON(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c CleanupCandidate
		if err := rows.Scan(&c.ID, &c.Kind, &c.Name, &c.Year, &c.Rating); err != nil {
			return nil, err
		}
		out[c.ID] = c
	}
	return out, rows.Err()
}

func idsJSON(ids []int64) string {
	b, _ := json.Marshal(ids)
	return string(b)
}

// splitIDs reads a comma list of ids, skipping anything else.
func splitIDs(s string) []int64 {
	var out []int64
	for _, p := range strings.Split(s, ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil {
			out = append(out, n)
		}
	}
	return out
}
