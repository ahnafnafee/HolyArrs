package mediafiles

import (
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// Two torrents equal on everything before seeders, 60 and 190 seeders
// (once one seeder band): the one with more seeders wins, not the older one.
func TestRankMoreSeedersInSameBand(t *testing.T) {
	rules := GoodEveryday()
	mk := func(name string, seeders int, age time.Duration) (ReleaseFacts, Verdict) {
		p := releasename.Parse(name, releasename.Hints{})
		set := SlotSet{Match: MatchTitle(p, showLibrary), SlotIDs: []int64{1}, Out: true, RuntimeMinutes: 45}
		rel := ReleaseFacts{Name: name, Parse: p, Size: 1200 * mb, Protocol: "torrent", Seeders: &seeders, PublishedAt: time.Now().Add(-age)}
		return rel, Judge(rel, set, rules)
	}
	r1, v1 := mk("Copper.Valley.S01E01.1080p.WEB.H264-FLUX", 60, 48*time.Hour)
	r2, v2 := mk("Copper.Valley.S01E01.1080p.WEB.H264-FLUX", 190, time.Hour)
	vs := []Verdict{v1, v2}
	Rank([]ReleaseFacts{r1, r2}, vs, rules)
	if vs[1].Rank != 1 {
		t.Errorf("190 seeders should rank first\n%s\n%s", dump(vs[0]), dump(vs[1]))
	}
}

// A missing seeder count ranks below any known one.
func TestRankSeederCountUnknownLast(t *testing.T) {
	rules := GoodEveryday()
	mk := func(seeders *int) (ReleaseFacts, Verdict) {
		name := "Copper.Valley.S01E01.1080p.WEB.H264-FLUX"
		p := releasename.Parse(name, releasename.Hints{})
		set := SlotSet{Match: MatchTitle(p, showLibrary), SlotIDs: []int64{1}, Out: true, RuntimeMinutes: 45}
		rel := ReleaseFacts{Name: name, Parse: p, Size: 1200 * mb, Protocol: "torrent", Seeders: seeders, PublishedAt: time.Now().Add(-time.Hour)}
		return rel, Judge(rel, set, rules)
	}
	five := 5
	r1, v1 := mk(nil)
	r2, v2 := mk(&five)
	vs := []Verdict{v1, v2}
	Rank([]ReleaseFacts{r1, r2}, vs, rules)
	if vs[0].Passed && vs[1].Rank != 1 {
		t.Errorf("a known seeder count should rank above a missing one\n%s\n%s", dump(vs[0]), dump(vs[1]))
	}
}

// The site claimed 5, trackers see 0 seeders: the listing's claim passes the
// "at least 1" rule, the real 0 ranks it below a release with 2 real seeders,
// and the reasons give both numbers.
func TestRealZeroPassesHardRuleButRanksLow(t *testing.T) {
	rules := GoodEveryday()
	mk := func(seeders int, claimed *int) (ReleaseFacts, Verdict) {
		name := "Copper.Valley.S01E01.1080p.WEB.H264-FLUX"
		p := releasename.Parse(name, releasename.Hints{})
		set := SlotSet{Match: MatchTitle(p, showLibrary), SlotIDs: []int64{1}, Out: true, RuntimeMinutes: 45, MinSeeders: ptr(1)}
		rel := ReleaseFacts{Name: name, Parse: p, Size: 1200 * mb, Protocol: "torrent", Seeders: &seeders, ClaimedSeeders: claimed, PublishedAt: time.Now().Add(-time.Hour)}
		return rel, Judge(rel, set, rules)
	}
	r1, v1 := mk(0, ptr(5))
	r2, v2 := mk(2, ptr(2))
	if !v1.Passed {
		t.Fatalf("a real 0 under a claim of 5 was refused\n%s", dump(v1))
	}
	said := false
	for _, r := range v1.Reasons {
		said = said || r.Detail == "the site said 5 seeders; trackers see 0"
	}
	if !said {
		t.Errorf("missing the both-numbers reason\n%s", dump(v1))
	}
	vs := []Verdict{v1, v2}
	Rank([]ReleaseFacts{r1, r2}, vs, rules)
	if vs[1].Rank != 1 || vs[0].Rank == 1 {
		t.Errorf("2 real seeders should rank above a real 0\n%s\n%s", dump(vs[0]), dump(vs[1]))
	}
}

// Listed 0 and trackers 0: no claim to stand on, still refused.
func TestListedZeroAndRealZeroStillRefused(t *testing.T) {
	rules := GoodEveryday()
	name := "Copper.Valley.S01E01.1080p.WEB.H264-FLUX"
	p := releasename.Parse(name, releasename.Hints{})
	set := SlotSet{Match: MatchTitle(p, showLibrary), SlotIDs: []int64{1}, Out: true, RuntimeMinutes: 45, MinSeeders: ptr(1)}
	rel := ReleaseFacts{Name: name, Parse: p, Size: 1200 * mb, Protocol: "torrent", Seeders: ptr(0), ClaimedSeeders: ptr(0), PublishedAt: time.Now().Add(-time.Hour)}
	if v := Judge(rel, set, rules); v.Passed {
		t.Fatalf("0 listed and 0 real passed\n%s", dump(v))
	}
}
