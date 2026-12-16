package library

import (
	"context"
	"database/sql"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// PlainCopyLabel labels the 1080p copy added beside a 4K main copy.
const PlainCopyLabel = "Main HD"

// Copies says which extra copy a new movie or show gets beside its main one.
// A zero folder or Pick rules id means the built-in choice.
type Copies struct {
	FourK       bool
	FourKFolder int64
	FourKRules  int64
	// Folder and Rules are the 1080p copy's, used when the main copy is 4K.
	Folder int64
	Rules  int64
}

// DefaultCopies reads the Movies and TV defaults' copy choice for kind,
// leaving out folders and Pick rules that can no longer be used.
func DefaultCopies(ctx context.Context, db *sql.DB, kind string) (Copies, error) {
	d, _, err := ReadTitleDefaults(ctx, db)
	if err != nil {
		return Copies{}, err
	}
	kd := d.Movie
	if kind == "show" {
		kd = d.Show
	}
	usable := func(table string, id int64) int64 {
		if UsableDefault(ctx, db, table, kind, id) {
			return id
		}
		return 0
	}
	return Copies{FourK: kd.FourK,
		FourKFolder: usable("library_folders", kd.FourKLibraryFolderID), FourKRules: usable("pick_rules", kd.FourKPickRulesID),
		Folder: usable("library_folders", kd.LibraryFolderID), Rules: usable("pick_rules", kd.PickRulesID)}, nil
}

// SecondCopy is the copy to add beside a new title's main one so that it has
// both a 1080p and a 4K Version: the 4K copy, or the 1080p copy when the main
// one is already 4K (mainFourK, or on the 4K Pick rules). mainIsFourK says
// which, so the main Version can be marked. ok is false when c asks for one
// copy only, or there are no 4K Pick rules to add the other on.
func SecondCopy(ctx context.Context, db *sql.DB, kind string, c Copies, mainRules int64, mainFourK bool, mainLabel string) (v VersionInput, mainIsFourK, ok bool, err error) {
	mainIsFourK = mainFourK
	if !c.FourK {
		return v, mainIsFourK, false, nil
	}
	rules := c.FourKRules
	if rules == 0 {
		if rules, err = rulesNamed(ctx, db, mediafiles.FourKName); err != nil {
			return v, mainIsFourK, false, err
		}
	}
	if rules == 0 {
		return v, mainIsFourK, false, nil
	}
	mainIsFourK = mainFourK || mainRules == rules
	if !mainIsFourK {
		v = VersionInput{Label: mediafiles.FourKName, FourK: true, PickRulesID: rules, LibraryFolderID: c.FourKFolder}
	} else {
		v = VersionInput{Label: PlainCopyLabel, PickRulesID: c.Rules, LibraryFolderID: c.Folder}
		if v.PickRulesID == 0 || v.PickRulesID == rules {
			// Never the main copy's 4K rules.
			if v.PickRulesID, err = rulesNamed(ctx, db, mediafiles.GoodEverydayName); err != nil || v.PickRulesID == 0 {
				return VersionInput{}, mainIsFourK, false, err
			}
		}
	}
	if strings.EqualFold(v.Label, MainLabelFor(mainIsFourK, mainLabel)) {
		return VersionInput{}, mainIsFourK, false, nil
	}
	return v, mainIsFourK, true, nil
}

// rulesNamed is the Pick rules of that name, or 0.
func rulesNamed(ctx context.Context, db database.Lister, name string) (int64, error) {
	found, err := database.Select[mediafiles.PickRules](ctx, db, "pick_rules", "name = ?", name)
	if err != nil || len(found) == 0 {
		return 0, err
	}
	return found[0].ID, nil
}

// MoreVersions are the copies an add from this choice asks for: nil takes
// the server's default ones.
func (c AdoptChoice) MoreVersions() []VersionInput {
	if c.NoSecondCopy {
		return []VersionInput{}
	}
	return nil
}
