package importer

import (
	"fmt"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A whole arc lands on its own episodes, and a file past the arc's end is left
// out: it is not the show's running number of that count.
func TestArcPackImport3078(t *testing.T) {
	const rel = "[Desu] Super Dragon Ball Heroes Big Bang Mission [1080p]"
	word := func(first int) []mediafiles.SeasonWord {
		return []mediafiles.SeasonWord{{Name: "Big Bang Mission", First: first}}
	}
	source := map[int]string{1: "Prison Planet Arc", 2: "Universal Conflict Arc", 3: "Universe Creation Arc", 4: "New Space-Time War Arc"}
	for what, c := range map[string]struct {
		names map[int]string
		words map[int][]mediafiles.SeasonWord
		from  int
		last  int // last file placed
		alias []string
	}{
		"name on season 3 only":   {source, map[int][]mediafiles.SeasonWord{3: word(0)}, 3, 11, nil},
		"name on both seasons":    {source, map[int][]mediafiles.SeasonWord{3: word(0), 4: word(12)}, 3, 19, nil},
		"everything wanted":       {source, map[int][]mediafiles.SeasonWord{3: word(0), 4: word(12)}, 1, 19, nil},
		"also a name of the show": {source, map[int][]mediafiles.SeasonWord{3: word(0), 4: word(12)}, 1, 19, []string{"Super Dragon Ball Heroes Big Bang Mission"}},
		"the source's own name":   {map[int]string{3: "Big Bang Mission"}, nil, 3, 11, nil},
	} {
		var eps []Episode
		for s, n := range []int{6, 13, 11, 8} {
			for e := 1; e <= n; e++ {
				id := int64(len(eps) + 1)
				wanted := s+1 >= c.from && (s+1 != 4 || c.words[4] != nil)
				eps = append(eps, Episode{Ref: mediafiles.EpisodeRef{ItemID: id, Season: s + 1, Episode: e, Absolute: int(id), AirDay: fmt.Sprintf("%d-01-%02d", 2018+s, e)}, SlotID: id, Wanted: wanted})
			}
		}
		var files []Candidate
		for i := 1; i <= 20; i++ {
			files = append(files, Candidate{Path: fmt.Sprintf("/dl/arc/[Desu] Super Dragon Ball Heroes Big Bang Mission - %02d [1080p].mkv", i), Size: 300 << 20})
		}
		show := mediafiles.TitleRef{ID: 2, Name: "Super Dragon Ball Heroes", Kind: "show", Aliases: c.alias, SeasonNames: c.names, SeasonWords: c.words}
		for i, s := range PlanEpisodes(files, ShowTarget{LibraryPath: t.TempDir(), FolderName: "SDBH", Show: show, Order: mediafiles.OrderAired, Episodes: eps, ReleaseName: rel}) {
			want := []int64{int64(19 + i + 1)} // season 3 starts at the 20th episode
			if i+1 > c.last {
				want = nil
			}
			if fmt.Sprint(s.TargetSlotIDs) != fmt.Sprint(want) {
				t.Errorf("%s, file %d: episodes %v, want %v (%s %v)", what, i+1, s.TargetSlotIDs, want, s.Method, s.Why)
			}
		}
	}
}
