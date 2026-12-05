package migrate

import (
	"slices"
	"testing"
)

// Seerr's REQUEST_4K, or both its movie and TV halves, become ask_four_k;
// one half alone is reported, not widened to both kinds.
func TestPlanMapsSeerrRequestFourK(t *testing.T) {
	s := &Snapshot{Kind: Seerr, Users: []User{
		{SourceID: 2, Name: "Both", Permissions: []string{"REQUEST", "REQUEST_4K_MOVIE", "REQUEST_4K_TV"}},
		{SourceID: 3, Name: "Half", Permissions: []string{"REQUEST", "REQUEST_4K_MOVIE"}},
		{SourceID: 4, Name: "Plain", Permissions: []string{"REQUEST"}},
	}}
	p := BuildPlan([]Input{{ID: 1, Snap: s}}, Choices{})
	for key, want := range map[string]bool{"person:seerr:2": true, "person:seerr:3": false, "person:seerr:4": false} {
		if got := slices.Contains(item(t, p, GroupPeople, key).Person.Perms, "ask_four_k"); got != want {
			t.Errorf("%s: ask_four_k %v", key, got)
		}
	}
	if _, ok := notMoved(p, "seerr users[1].permissions"); !ok {
		t.Error("a single 4K half was not reported")
	}
}
