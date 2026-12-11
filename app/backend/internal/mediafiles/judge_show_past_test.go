package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A release may split a finale the show keeps as one episode, so its run
// ends one number past the season. Only that is forgiven.
func TestMatchRunOnePastTheSeason(t *testing.T) {
	var eps []EpisodeRef
	for n := 1; n <= 9; n++ {
		eps = append(eps, EpisodeRef{ItemID: int64(n), Season: 8, Episode: n})
	}
	hole := append(append([]EpisodeRef{}, eps[:4]...), eps[5:]...)
	for _, c := range []struct {
		name  string
		eps   []EpisodeRef
		found int
		past  string
	}{
		{"Brooklyn Nine-Nine / S8E1-10 of 10 [2021, BDRip 1080p]", eps, 9, "S08E10"},
		{"Show.S08E01-E10.1080p.WEB", eps, 9, "S08E10"},
		{"Show.S08E09E10.1080p.WEB", eps, 1, "S08E10"},
		{"Show.S08E01-E09.1080p.WEB", eps, 9, ""},
		{"Show.S08E01-E11.1080p.WEB", eps, 0, ""},  // two past
		{"Show.S08E10.1080p.WEB", eps, 0, ""},      // only the unknown one
		{"Show.S08E08E10.1080p.WEB", eps, 0, ""},   // not a run
		{"Show.S08E04-E05.1080p.WEB", hole, 0, ""}, // a hole, not the end
		{"Show.S09E01-E02.1080p.WEB", eps, 0, ""},
	} {
		got, past, why := MatchRun(releasename.Parse(c.name, releasename.Hints{Show: true}), OrderAired, c.eps)
		if len(got) != c.found || past != c.past || (c.found == 0) != (why != "") {
			t.Errorf("%s: %d found, past %q, why %q", c.name, len(got), past, why)
		}
	}
}
