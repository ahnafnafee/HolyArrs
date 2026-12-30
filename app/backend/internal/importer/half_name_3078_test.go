package importer

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A download picked for S02E05 whose file says the next episode's name is
// not that episode: it is left for a person, not filed as S02E05. A
// file that gives no name, or the episode's own, still is.
func TestPlanEpisodesFileNamesAnotherEpisode(t *testing.T) {
	const plain = "Some.Show.S02E05.DVDRip.x264-BoB"
	for file, want := range map[string]bool{
		"Some.Show.S02E05.For.the.Title.of.Strongest.DVDRip.x264-BoB.mkv": false,
		"Some.Show.S02E05.Change.Tears.to.Courage.DVDRip.x264-BoB.mkv":    true,
		"Some.Show.S02E05.DVDRip.x264-BoB.mkv":                            true,
	} {
		tgt := ShowTarget{LibraryPath: "/lib", FolderName: "Some Show", Order: mediafiles.OrderAired, ReleaseName: plain, Show: mediafiles.TitleRef{ID: 1, Name: "Some Show"},
			Episodes: []Episode{
				{Ref: mediafiles.EpisodeRef{ItemID: 5, Season: 2, Episode: 5, Name: "Change Tears to Courage: Kaoru Kamiya's Choice"}, SlotID: 5, Wanted: true},
				{Ref: mediafiles.EpisodeRef{ItemID: 6, Season: 2, Episode: 6, Name: "For the Title of Strongest: Aoshi's New Conflict"}, SlotID: 6},
			}}
		for _, s := range PlanEpisodes([]Candidate{{Path: "/dl/x/" + file, Size: 1 << 30}}, tgt) {
			if got := s.Method == "hardlink"; got != want {
				t.Errorf("%s: %s on %v, %v", file, s.Method, s.TargetSlotIDs, s.Why)
			}
		}
	}
	// Picked by hand although its name says the other episode: that choice stays.
	const forced = "Some.Show.S02E05.For.the.Title.of.Strongest.DVDRip.x264-BoB"
	tgt := ShowTarget{LibraryPath: "/lib", FolderName: "Some Show", Order: mediafiles.OrderAired, ReleaseName: forced, Show: mediafiles.TitleRef{ID: 1, Name: "Some Show"},
		Episodes: []Episode{
			{Ref: mediafiles.EpisodeRef{ItemID: 5, Season: 2, Episode: 5, Name: "Change Tears to Courage: Kaoru Kamiya's Choice"}, SlotID: 5, Wanted: true},
			{Ref: mediafiles.EpisodeRef{ItemID: 6, Season: 2, Episode: 6, Name: "For the Title of Strongest: Aoshi's New Conflict"}, SlotID: 6},
		}}
	if s := PlanEpisodes([]Candidate{{Path: "/dl/x/" + forced + ".mkv", Size: 1 << 30}}, tgt); len(s) != 1 || s[0].Method != "hardlink" {
		t.Errorf("a forced pick: %+v", s)
	}
}
