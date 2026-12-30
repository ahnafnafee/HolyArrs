package importer

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const editionDiffersWhy = "the new edition differs from the copy in place; choose another Version"

// upgradeOverEdition imports a plain 1080p file over a 720p copy whose name gave it an edition, into a Version that asks for no edition.
func upgradeOverEdition(t *testing.T, oldEdition string) (*mediafiles.Import, mediafiles.File) {
	t.Helper()
	w, _, oldID := upgradeWorld(t, "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS", "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS",
		"Dune.Part.Two.2024.720p.HDTV.x264-OTHER")
	ctx := context.Background()
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE files SET media_info = json_object('edition', ?, 'edition_source', 'name') WHERE id = ?`, oldEdition, oldID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	imp, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var old mediafiles.File
	if err := database.Get(ctx, w.s.Read(), "files", oldID, &old); err != nil {
		t.Fatal(err)
	}
	return imp, old
}

// A remaster, a theatrical copy or a Criterion release is the cut a plain release has, so an upgrade without the word replaces it without asking.
func TestUpgradeReplacesARemasterOfTheSameCut(t *testing.T) {
	for _, edition := range []string{"Remastered", "Theatrical", "Criterion"} {
		imp, old := upgradeOverEdition(t, edition)
		if imp.State != "done" || old.State != "replaced" {
			t.Fatalf("%s: import %s, old copy %s, why %v", edition, imp.State, old.State, imp.Plan[0].Why)
		}
	}
}

func TestCutKey(t *testing.T) {
	for _, c := range []struct {
		old, new string
		same     bool
	}{
		{"Remastered", "", true}, {"REMASTERED", "Theatrical", true}, {"Theatrical", "", true},
		{"Directors Cut", "", false}, {"Directors Cut", "Remastered", false}, {"Directors Cut", "Theatrical", false},
		{"Directors Cut", "directors-cut", true}, {"Extended", "Unrated", false}, {"", "Extended", true},
		{"Criterion", "", true}, {"CRITERION", "Remastered", true}, {"Directors Cut", "Criterion", false},
		{ParsedEdition("Heat 1995 Criterion Collection 1080p Blu-ray Remux AVC DTS-HD MA 5.1-GRP"),
			ParsedEdition("Heat 1995 UHD BluRay 2160p DDP5.1 DV HDR x265-GRP2"), true},
	} {
		blocks := CutKey(c.old) != "" && CutKey(c.old) != CutKey(c.new)
		if blocks == c.same {
			t.Errorf("old %q new %q: blocks %v", c.old, c.new, blocks)
		}
	}
}

// A named cut still keeps a file that does not say it is the same cut.
func TestUpgradeKeepsAnotherCut(t *testing.T) {
	for _, edition := range []string{"Directors Cut", "Extended", "IMAX", "Uncut", "Final Cut"} {
		imp, old := upgradeOverEdition(t, edition)
		if imp.State == "done" || old.State != "present" || !slices.Contains(imp.Plan[0].Why, editionDiffersWhy) {
			t.Fatalf("%s: import %s, old copy %s, why %v", edition, imp.State, old.State, imp.Plan[0].Why)
		}
	}
}
