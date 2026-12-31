package importer

import (
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestPlanCompactSeasonPackEpisode(t *testing.T) {
	const pack = "Mad Men Season 2 - COMPLETE S02 720p BRRip  x264 [MKV,AC3,5.1] Ehhhh"
	target := dragonTarget()
	target.FolderName = "Mad Men"
	target.Show = mediafiles.TitleRef{Name: "Mad Men", Year: 2007}
	target.Episodes = []Episode{
		{Ref: mediafiles.EpisodeRef{ItemID: 1, Season: 2, Episode: 1}, SlotID: 1, Wanted: true},
		{Ref: mediafiles.EpisodeRef{ItemID: 2, Season: 3, Episode: 1}, SlotID: 2, Wanted: true},
	}
	for _, tc := range []struct {
		release, name string
		want          bool
	}{
		{pack, "S0201 - For Those Who Think Young - Ehhhh.mkv", true},
		{pack, "S0301 - Another Season.mkv", false},
		{pack, "S0299 - Unknown Episode.mkv", false},
		{"", "S0201 - No Season Pack.mkv", false},
		{"Other.Show.S02.720p.BRRip.x264", "S0201 - Other Show.mkv", false},
	} {
		target.ReleaseName = tc.release
		plan := PlanEpisodes([]Candidate{{Path: filepath.Join("dl", pack, tc.name), Size: 1}}, target)
		step := plan[0]
		if (step.Method == "hardlink") != tc.want || tc.want && (len(step.TargetSlotIDs) != 1 || step.TargetSlotIDs[0] != 1) {
			t.Errorf("%q: %+v", tc.name, step)
		}
	}
}
