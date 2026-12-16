package migrate

import (
	"slices"
	"testing"
)

// Seerr's movie and series auto-approve each become their own permission.
func TestSeerrAutoApproveComesPerKind(t *testing.T) {
	s := &Snapshot{Kind: Seerr, Users: []User{
		{SourceID: 1, Name: "luis", Admin: true, Owner: true, Permissions: []string{"ADMIN"}},
		{SourceID: 2, Name: "Omar", Permissions: []string{"REQUEST", "AUTO_APPROVE_MOVIE"}},
		{SourceID: 3, Name: "Kim", Permissions: []string{"REQUEST", "AUTO_APPROVE_TV"}},
		{SourceID: 4, Name: "Sam", Permissions: []string{"REQUEST", "AUTO_APPROVE"}},
	}}
	p := BuildPlan([]Input{{1, s}}, Choices{})
	for key, want := range map[string][]string{
		"person:seerr:2": {"ask", "auto_approve"},
		"person:seerr:3": {"ask", "auto_approve_shows"},
		"person:seerr:4": {"ask", "auto_approve", "auto_approve_shows"},
	} {
		if got := item(t, p, GroupPeople, key).Person.Perms; !slices.Equal(got, want) {
			t.Errorf("%s perms %v, want %v", key, got, want)
		}
	}
	for _, n := range p.NotMoved {
		if n.Why == "no HolyArrs permission matches these" {
			t.Errorf("left behind: %+v", n)
		}
	}
}
