package importer

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A pack listed once per episode keeps the name of the first listing, S01E01,
// while E04 joined its download (#3237). Each file is only its own episode's:
// E01's never fills E04, also when E01 was placed before.
func TestPlanJoinedEpisodeGetsItsOwnFile(t *testing.T) {
	const e1, e4 = "/dl/p/Copper.Valley.S01E01.1080p.WEB.H264-GRP.mkv", "/dl/p/Copper.Valley.S01E04.1080p.WEB.H264-GRP.mkv"
	for name, tc := range map[string]struct {
		first  bool // E01 still waits
		forced bool // S01E01 was picked by force for E02, which was placed
		files  []Candidate
		want   map[string]int64
	}{
		"both":                          {true, false, []Candidate{{Path: e1, Size: 9}, {Path: e4, Size: 5}}, map[string]int64{e1: 11, e4: 14}},
		"the first was placed":          {false, false, []Candidate{{Path: e1, Size: 9}, {Path: e4, Size: 5}}, map[string]int64{e4: 14}},
		"only the first's file is here": {false, false, []Candidate{{Path: e1, Size: 9}}, map[string]int64{}},
		"picked by force for another":   {false, true, []Candidate{{Path: e1, Size: 9}}, map[string]int64{}},
	} {
		ns := mediafiles.NamingDefaults()
		tgt := ShowTarget{LibraryPath: "/lib", FolderName: "Copper Valley", Show: mediafiles.TitleRef{Name: "Copper Valley"}, Order: mediafiles.OrderAired, Naming: &ns,
			ReleaseName: "Copper.Valley.S01E01.1080p.WEB.H264-GRP", Episodes: []Episode{
				{Ref: mediafiles.EpisodeRef{ItemID: 1, Season: 1, Episode: 1}, SlotID: 11, Wanted: tc.first, asked: !tc.forced},
				{Ref: mediafiles.EpisodeRef{ItemID: 2, Season: 1, Episode: 2}, SlotID: 12, asked: tc.forced},
				{Ref: mediafiles.EpisodeRef{ItemID: 4, Season: 1, Episode: 4}, SlotID: 14, Wanted: true, asked: true}}}
		got := map[string]int64{}
		for _, s := range PlanEpisodes(tc.files, tgt) {
			if s.Method == "hardlink" && len(s.TargetSlotIDs) == 1 {
				got[s.SourceFile] = s.TargetSlotIDs[0]
			}
		}
		if len(got) != len(tc.want) || got[e1] != tc.want[e1] || got[e4] != tc.want[e4] {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}
