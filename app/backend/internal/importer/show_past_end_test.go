package importer

import (
	"context"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A double file for a finale the show keeps as one episode fills that episode.
func TestPlanTakesDoubleFileOnePastTheSeason(t *testing.T) {
	tgt := ShowTarget{LibraryPath: "/lib", FolderName: "Copper Valley", Show: mediafiles.TitleRef{Name: "Copper Valley"}, Order: mediafiles.OrderAired,
		Episodes: []Episode{{Ref: mediafiles.EpisodeRef{ItemID: 3, Season: 1, Episode: 3}, SlotID: 13, Wanted: true}}}
	s := PlanEpisodes([]Candidate{{Path: "/dl/x/Copper.Valley.S01E03E04.1080p.WEB.mkv", Size: 1}}, tgt)
	if s[0].Method != "hardlink" || len(s[0].TargetSlotIDs) != 1 || s[0].TargetSlotIDs[0] != 13 {
		t.Errorf("%s %v", s[0].Method, s[0].Why)
	}
}

// A pack with one part more than the show has: every known episode is
// imported and the extra file stays behind without stopping the import. The
// import reads as partly done: the extra file still waits for a person (#2571).
func TestShowImportOfPackWithOneExtraPart(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, "Copper.Valley.S01E01.mkv", "Copper.Valley.S01E02.mkv", "Copper.Valley.S01E03.mkv",
		"Copper.Valley.S01E04.mkv", "Copper.Valley.S01E05.mkv")
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "partly_done" {
		t.Fatalf("import: %v %+v", err, imp)
	}
	for n := 1; n <= 4; n++ {
		if f := importedFile(t, w, n); !strings.Contains(f.RelativePath, "S01E0") {
			t.Errorf("episode %d: %s", n, f.RelativePath)
		}
	}
}
