package mediafiles

import (
	"slices"
	"testing"
)

// A Release turned down once stays refused when another indexer posts it
// written differently: the old apps' blocklists keep the name of the file
// they grabbed, with its extension, while indexers post dots or spaces.
// Another release of the same film is not caught by that.
func TestTurnedDownSurvivesRewrittenName(t *testing.T) {
	rules := GoodEveryday()
	const blocked = "Saltwater.Choir.2022.1080p.WEB-DL.x264-TINCAN.mkv"
	for _, c := range []struct {
		name, hash string
		list       []string
		refused    bool
	}{
		{"Saltwater.Choir.2022.1080p.WEB-DL.x264-TINCAN.mkv", "", []string{blocked}, true},
		{"Saltwater.Choir.2022.1080p.WEB-DL.x264-TINCAN", "", []string{blocked}, true},
		{"Saltwater Choir 2022 1080p WEB-DL x264-TINCAN", "", []string{blocked}, true},
		{"SALTWATER.CHOIR.2022.1080P.WEB-DL.X264-TINCAN", "", []string{blocked}, true},
		{"Saltwater.Choir.2022.1080p.WEB-DL.x264-TINCAN.mkv", "", []string{"Saltwater Choir 2022 1080p WEB-DL x264-TINCAN"}, true},
		{"Saltwater.Choir.2022.1080p.WEB-DL.x264-OTHERS", "", []string{blocked}, false},
		{"Saltwater.Choir.2022.1080p.WEB-DL.x265-TINCAN", "", []string{blocked}, false},
		{"Saltwater.Choir.2022.1080p.WEB-DL.x264-OTHERS", "ABCDEF0123", []string{"abcdef0123"}, true},
		{"Saltwater.Choir.2022.1080p.WEB-DL.x264-OTHERS", "", nil, false},
	} {
		rel := release(row{Name: c.name})
		if c.hash != "" {
			rel.InfoHash = c.hash
		}
		set := setFor(t, rel, nil)
		set.TurnedDown = TurnedDownKeys(c.list)
		if got := slices.Contains(codes(Judge(rel, set, rules), "fail"), "hard.turned_down"); got != c.refused {
			t.Errorf("%q against %v: refused=%v, want %v", c.name, c.list, got, c.refused)
		}
	}
}
