package library

import (
	"context"
	"database/sql"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// PickRulesFolders are the Library folders set on a Pick rules: where new
// movies and shows on those rules go when nobody picked a folder. 0 is none.
type PickRulesFolders struct {
	Movie int64 `json:"movie_folder_id"`
	Show  int64 `json:"show_folder_id"`
}

// ReadPickRulesFolders reads the folders of every Pick rules that has one.
func ReadPickRulesFolders(ctx context.Context, db database.Lister) (map[int64]PickRulesFolders, error) {
	rows, err := db.QueryContext(ctx, "SELECT pick_rules_id, kind, library_folder_id FROM pick_rules_folders")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]PickRulesFolders{}
	for rows.Next() {
		var id, folder int64
		var kind string
		if err := rows.Scan(&id, &kind, &folder); err != nil {
			return nil, err
		}
		f := out[id]
		if kind == "movie" {
			f.Movie = folder
		} else {
			f.Show = folder
		}
		out[id] = f
	}
	return out, rows.Err()
}

// RulesFolder is the Library folder new titles of kind (movie or show) on
// the Pick rules go to, or 0 when none is set or it cannot take them.
func RulesFolder(ctx context.Context, db database.Querier, rules int64, kind string) int64 {
	if rules == 0 {
		return 0
	}
	var id int64
	_ = db.QueryRowContext(ctx, "SELECT library_folder_id FROM pick_rules_folders WHERE pick_rules_id = ? AND kind = ?", rules, kind).Scan(&id)
	if id == 0 {
		return 0
	}
	if ok, err := mediafiles.FolderTakes(ctx, db, id, kind); err != nil || !ok {
		return 0
	}
	return id
}

// setRulesFolders saves the folders sent for Pick rules id; a nil one stays
// as it is, 0 clears it. A kind the rules no longer cover loses its folder.
func setRulesFolders(tx *sql.Tx, id int64, kinds []string, movie, show *int64) error {
	for _, c := range []struct {
		kind   string
		folder *int64
	}{{"movie", movie}, {"show", show}} {
		covered := slices.Contains(kinds, c.kind)
		if c.folder == nil && covered {
			continue
		}
		if _, err := tx.Exec("DELETE FROM pick_rules_folders WHERE pick_rules_id = ? AND kind = ?", id, c.kind); err != nil {
			return err
		}
		if !covered || *c.folder == 0 {
			continue
		}
		ok, err := mediafiles.FolderTakes(context.Background(), tx, *c.folder, c.kind)
		if err != nil {
			return err
		}
		if !ok {
			return ErrBadFolder
		}
		if _, err := tx.Exec("INSERT INTO pick_rules_folders (pick_rules_id, kind, library_folder_id) VALUES (?, ?, ?)", id, c.kind, *c.folder); err != nil {
			return err
		}
	}
	return nil
}
