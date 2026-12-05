package migrate

import (
	"fmt"
	"strings"
	"testing"
)

// Each Bazarr site gets the reason that fits it: a site we have that needs an
// account, Addic7ed through Gestdown, or one we lack. The kind's case does not matter.
func TestPlanSubtitleSiteReasons(t *testing.T) {
	cases := map[string]string{"opensubtitlescom": "needs your own account", "subdl": "needs your own account", "napisy24": "needs your own account",
		"assrt": "needs your own account", "OpenSubtitlesCom": "needs your own account", "addic7ed": "Gestdown",
		"opensubtitles": "no subtitle site of this kind", "jimaku": "no subtitle site of this kind", "": "no subtitle site of this kind"}
	var prs []Provider
	var kinds []string
	for k := range cases {
		prs = append(prs, Provider{Name: "site " + k, Kind: k})
		kinds = append(kinds, k)
	}
	s := &Snapshot{Kind: Bazarr, Subtitles: &SubtitleSetup{Providers: prs}}
	p := BuildPlan([]Input{{1, s}}, Choices{})
	for i, k := range kinds {
		n, ok := notMoved(p, fmt.Sprintf("bazarr subtitles.providers[%d]", i))
		if !ok || !strings.Contains(n.Why, cases[k]) {
			t.Errorf("%q: %+v", k, n)
		}
	}
}
