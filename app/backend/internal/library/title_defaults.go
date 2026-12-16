package library

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// ErrBadFolder says a Movies and TV default names a Library folder that is
// gone or holds another kind.
var ErrBadFolder = errors.New("that Library folder is gone or is not for this kind")

// KindDefaults are what a new movie or show gets when the add leaves a field
// out. 0 means the first folder of that kind and the folder's own Pick rules.
type KindDefaults struct {
	LibraryFolderID int64 `json:"library_folder_id"`
	PickRulesID     int64 `json:"pick_rules_id"`
	KeepUpToDate    bool  `json:"keep_up_to_date"`
	SearchOnAdd     bool  `json:"search_on_add"`
	// FourK also keeps a 4K Version of each new title, in its own Library
	// folder and on its own Pick rules. 0 means the Pick rules' folder or
	// the main copy's, and the Pick rules named 4K.
	FourK                bool  `json:"four_k"`
	FourKLibraryFolderID int64 `json:"four_k_library_folder_id"`
	FourKPickRulesID     int64 `json:"four_k_pick_rules_id"`
}

// TitleDefaults are the Movies and TV defaults.
type TitleDefaults struct {
	Movie KindDefaults `json:"movie"`
	Show  KindDefaults `json:"show"`
}

// BuiltInTitleDefaults are the values before anything is saved: keep up to
// date on for both, search when added on for movies and off for shows.
func BuiltInTitleDefaults() TitleDefaults {
	return TitleDefaults{Movie: KindDefaults{KeepUpToDate: true, SearchOnAdd: true}, Show: KindDefaults{KeepUpToDate: true}}
}

// TitleDefaultKeys are the settings keys (group what_to_pick).
var TitleDefaultKeys = []string{"movie_library_folder_id", "movie_pick_rules_id", "movie_keep_up_to_date", "movie_search_on_add",
	"show_library_folder_id", "show_pick_rules_id", "show_keep_up_to_date", "show_search_on_add",
	"movie_four_k", "movie_four_k_library_folder_id", "movie_four_k_pick_rules_id",
	"show_four_k", "show_four_k_library_folder_id", "show_four_k_pick_rules_id"}

func (d *TitleDefaults) field(key string) (*KindDefaults, string) {
	if len(key) > 6 && key[:6] == "movie_" {
		return &d.Movie, key[6:]
	}
	return &d.Show, key[5:]
}

// ReadTitleDefaults reads the Movies and TV defaults and which keys were saved.
func ReadTitleDefaults(ctx context.Context, db database.Lister) (TitleDefaults, map[string]bool, error) {
	d := BuiltInTitleDefaults()
	saved := map[string]bool{}
	args := make([]any, len(TitleDefaultKeys))
	for i, k := range TitleDefaultKeys {
		args[i] = k
	}
	rows, err := db.QueryContext(ctx, `SELECT key, value FROM settings WHERE grp = 'what_to_pick' AND key IN (?`+strings.Repeat(", ?", len(args)-1)+`)`, args...)
	if err != nil {
		return d, saved, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return d, saved, err
		}
		kd, name := d.field(k)
		switch name {
		case "library_folder_id":
			kd.LibraryFolderID, _ = strconv.ParseInt(v, 10, 64)
		case "pick_rules_id":
			kd.PickRulesID, _ = strconv.ParseInt(v, 10, 64)
		case "keep_up_to_date":
			kd.KeepUpToDate = v == "true"
		case "search_on_add":
			kd.SearchOnAdd = v == "true"
		case "four_k":
			kd.FourK = v == "true"
		case "four_k_library_folder_id":
			kd.FourKLibraryFolderID, _ = strconv.ParseInt(v, 10, 64)
		case "four_k_pick_rules_id":
			kd.FourKPickRulesID, _ = strconv.ParseInt(v, 10, 64)
		}
		saved[k] = true
	}
	return d, saved, rows.Err()
}

// SavedKeep is the saved Keep up to date default for kind ("movie" or
// "show"), or nil when none was saved, so an add that takes it leaves the
// built-in choice to the add.
func SavedKeep(ctx context.Context, db database.Lister, kind string) (*bool, error) {
	d, saved, err := ReadTitleDefaults(ctx, db)
	if err != nil || !saved[kind+"_keep_up_to_date"] {
		return nil, err
	}
	keep := d.Movie.KeepUpToDate
	if kind == "show" {
		keep = d.Show.KeepUpToDate
	}
	return &keep, nil
}

// AdoptKeep is the Keep up to date an import adds a folder with: the saved
// default for kind, or nil (the add's own choice) when none was saved, when
// the move from Sonarr or Radarr brings the folder, or when the person chose
// "Episodes I have, plus future ones", which only means something kept.
func AdoptKeep(ctx context.Context, db database.Lister, kind string, c AdoptChoice) (*bool, error) {
	if c.FromMove || c.Seasons == SeasonsHave {
		return nil, nil
	}
	return SavedKeep(ctx, db, kind)
}

func checkKindDefaults(tx *sql.Tx, kind string, kd KindDefaults) error {
	// A 4K choice that is switched off is kept but not checked: its folder
	// may be gone, and the page hides the field.
	if !kd.FourK {
		kd.FourKLibraryFolderID, kd.FourKPickRulesID = 0, 0
	}
	for _, folder := range []int64{kd.LibraryFolderID, kd.FourKLibraryFolderID} {
		if folder == 0 {
			continue
		}
		var k string
		err := tx.QueryRow("SELECT kind FROM library_folders WHERE id = ?", folder).Scan(&k)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && k != kind) {
			return ErrBadFolder
		} else if err != nil {
			return err
		}
	}
	for _, id := range []int64{kd.PickRulesID, kd.FourKPickRulesID} {
		if id != 0 {
			if err := PickRulesFor(tx, &id, kind); err != nil {
				return err
			}
		}
	}
	return nil
}

// SetTitleDefaults checks and stores the Movies and TV defaults named in
// keys (TitleDefaultKeys; nil stores them all). A key left out stays as it
// is, unsaved when it was never saved, and a kind with no key is not checked.
func SetTitleDefaults(ctx context.Context, s *database.Store, d TitleDefaults, keys []string, by domain.Actor) error {
	if keys == nil {
		keys = TitleDefaultKeys
	}
	return s.Write(ctx, func(tx *sql.Tx) error {
		for _, kind := range []string{"movie", "show"} {
			if !slices.ContainsFunc(keys, func(k string) bool { return strings.HasPrefix(k, kind+"_") }) {
				continue
			}
			kd := d.Movie
			if kind == "show" {
				kd = d.Show
			}
			if err := checkKindDefaults(tx, kind, kd); err != nil {
				return err
			}
		}
		now := database.FormatTime(time.Now())
		for _, k := range keys {
			if !slices.Contains(TitleDefaultKeys, k) {
				continue
			}
			kd, name := d.field(k)
			v := map[string]string{"library_folder_id": strconv.FormatInt(kd.LibraryFolderID, 10), "pick_rules_id": strconv.FormatInt(kd.PickRulesID, 10),
				"keep_up_to_date": strconv.FormatBool(kd.KeepUpToDate), "search_on_add": strconv.FormatBool(kd.SearchOnAdd),
				"four_k": strconv.FormatBool(kd.FourK), "four_k_library_folder_id": strconv.FormatInt(kd.FourKLibraryFolderID, 10),
				"four_k_pick_rules_id": strconv.FormatInt(kd.FourKPickRulesID, 10)}[name]
			_, err := tx.Exec(`INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('what_to_pick', ?, ?, ?, ?, ?, ?)
				ON CONFLICT (grp, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
				k, v, now, ActorText(by), now, ActorText(by))
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// UsableDefault says a saved folder or Pick rules id still exists and fits
// kind; a gone one falls back to the built-in choice (0).
func UsableDefault(ctx context.Context, db database.Querier, table, kind string, id int64) bool {
	if id == 0 {
		return false
	}
	var n int
	switch table {
	case "library_folders":
		_ = db.QueryRowContext(ctx, "SELECT count(*) FROM library_folders WHERE id = ? AND kind = ? AND look_only = 0", id, kind).Scan(&n)
	case "pick_rules":
		_ = db.QueryRowContext(ctx, `SELECT count(*) FROM pick_rules WHERE id = ? AND kinds NOT LIKE '%"music"%'`, id).Scan(&n)
	}
	return n == 1
}
