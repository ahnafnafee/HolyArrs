package migrate

import (
	"slices"
	"strings"
	"testing"
)

// Someone who may ask for movies and for shows may ask here. One half alone
// is not widened to both, and is listed.
func TestSeerrSplitAskPermission(t *testing.T) {
	for _, c := range []struct {
		name   string
		has    []string
		ask    bool
		listed string
	}{
		{"both halves", []string{"REQUEST_MOVIE", "REQUEST_TV"}, true, ""},
		{"whole", []string{"REQUEST"}, true, ""},
		{"whole and a half", []string{"REQUEST", "REQUEST_MOVIE"}, true, ""},
		{"movies only", []string{"REQUEST_MOVIE"}, false, "REQUEST_MOVIE"},
		{"shows only", []string{"REQUEST_TV"}, false, "REQUEST_TV"},
		{"admin who comes over as a member", []string{"ADMIN"}, true, ""},
		{"admin with one half", []string{"ADMIN", "REQUEST_MOVIE"}, true, ""},
		{"none", nil, false, ""},
	} {
		p := BuildPlan([]Input{{ID: 1, Snap: &Snapshot{Kind: Seerr, Users: []User{{SourceID: 5, Name: "Bo", Permissions: c.has}}}}}, Choices{})
		if got := slices.Contains(item(t, p, GroupPeople, "person:seerr:5").Person.Perms, "ask"); got != c.ask {
			t.Errorf("%s: ask %v", c.name, got)
		}
		n, ok := notMoved(p, "seerr users[0].permissions")
		if ok != (c.listed != "") || ok && !strings.Contains(n.What, c.listed) {
			t.Errorf("%s: listed %+v", c.name, n)
		}
	}
	p := BuildPlan([]Input{{ID: 1, Snap: &Snapshot{Kind: Seerr, Users: []User{{SourceID: 1, Name: "Al", Owner: true}}}}}, Choices{})
	if al := item(t, p, GroupPeople, "person:seerr:1").Person; al.Role != "member" || !slices.Contains(al.Perms, "ask") {
		t.Errorf("the old owner without This is me: %+v", al)
	}
}
