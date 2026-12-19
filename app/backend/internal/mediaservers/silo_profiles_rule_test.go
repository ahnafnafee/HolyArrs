package mediaservers

import (
	"reflect"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A rule waits for every chosen person. One the watch history no longer has
// (a shared Silo account whose plays moved to its profiles, or a removed
// account) finished nothing, so the rule must not loosen and pick more.
func TestFinishedByChosenPersonGone(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	alice, profile := watchAccount{2, "alice"}, watchAccount{1, "7:p-kid"}
	seen := map[seenKey]time.Time{{title: 1}: now.AddDate(0, 0, -60)}
	s := &cleanupSnap{watchOn: true, people: []watchAccount{alice, profile},
		seen:   map[watchAccount]map[seenKey]time.Time{alice: seen, profile: seen},
		titles: []mediafiles.CleanupCandidate{{ID: 1, Kind: "movie"}}}
	for _, c := range []struct {
		name   string
		people []string
		want   []int64
	}{
		{"account moved to its profiles", []string{"1:7", "2:alice"}, []int64{}},
		{"account removed", []string{"2:alice", "3:bob"}, []int64{}},
		{"only gone people", []string{"3:bob"}, []int64{}},
		{"everyone present", []string{"2:alice", "1:7:p-kid"}, []int64{1}},
		{"nobody chosen means everyone", nil, []int64{1}},
	} {
		rule := CleanupRule{Kind: "movie", Conditions: CleanupConditions{FinishedBy: &FinishedBy{People: c.people, Days: 30}}}
		if got := picked(rule, s, now); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: picked %v, want %v", c.name, got, c.want)
		}
	}
}
