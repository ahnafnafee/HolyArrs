package library

import (
	"maps"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestPairEpisodes(t *testing.T) {
	type pairs = map[int64][]int64
	list := func(eps ...mediafiles.Item) []mediafiles.Item { return eps }
	for _, c := range []struct {
		name     string
		from, to []mediafiles.Item
		known    map[int64]int64
		want     pairs
	}{
		{"shifted", list(numbered(8, 4, 8, "2007-11-15", "The Deposition"), numbered(12, 4, 12, "2008-05-01", "Did I Stutter?")),
			list(numbered(1, 4, 8, "2007-10-18", "Money (2)"), numbered(2, 4, 12, "2007-11-15", "The Deposition"), numbered(3, 4, 16, "2008-05-01", "Did I Stutter?")), nil, pairs{8: {2}, 12: {3}}},
		{"one is two there", list(numbered(4, 4, 4, "2007-10-18", "Money")), list(numbered(2, 4, 8, "2007-10-18", "Money (2)"), numbered(1, 4, 7, "2007-10-18", "Money (1)")), nil, pairs{4: {2, 1}}},
		{"two are one there", list(numbered(1, 4, 7, "2007-10-18", "Money (1)"), numbered(2, 4, 8, "2007-10-18", "Money (2)")), list(numbered(4, 4, 4, "2007-10-18", "Money")), nil, pairs{1: {4}, 2: {4}}},
		{"other language, season cut elsewhere", list(numbered(1, 1, 13, "2020-04-01", "Ein Anfang"), numbered(2, 1, 14, "2020-04-08", "Ein Ende")),
			list(numbered(11, 2, 1, "2020-04-01", "A Start"), numbered(12, 2, 2, "2020-04-08", "An End")), nil, pairs{1: {11}, 2: {12}}},
		{"other language, two a day", list(numbered(1, 1, 1, "2020-04-01", "Eins"), numbered(2, 1, 2, "2020-04-01", "Zwei")),
			list(numbered(11, 1, 1, "2020-04-01", "One"), numbered(12, 1, 2, "2020-04-01", "Two")), nil, pairs{1: {11}, 2: {12}}},
		{"no days", list(numbered(1, 1, 1, "", "A"), numbered(2, 1, 2, "", "")), list(numbered(11, 1, 1, "", "A"), numbered(12, 1, 2, "", "B")), nil, pairs{1: {11}, 2: {12}}},
		{"same number, plainly another", list(numbered(1, 1, 5, "2020-01-01", "Alpha")), list(numbered(11, 1, 5, "2020-03-01", "Beta"), numbered(12, 1, 6, "2020-03-08", "Gamma")), nil, pairs{}},
		{"counted names, a day apart", list(numbered(1, 1, 1, "2020-05-02", "Episode 1"), numbered(2, 1, 2, "2020-05-03", "Episode 2")),
			list(numbered(11, 1, 1, "2020-05-03", "Episode 1"), numbered(12, 1, 2, "2020-05-04", "Episode 2")), nil, pairs{1: {11}, 2: {12}}},
		{"same names, a week apart", list(numbered(1, 1, 1, "2020-05-01", "Alpha"), numbered(2, 1, 2, "2020-05-08", "Beta"), numbered(3, 1, 3, "2020-05-15", "Gamma")),
			list(numbered(11, 1, 1, "2020-05-08", "Alpha"), numbered(12, 1, 2, "2020-05-15", "Beta"), numbered(13, 1, 3, "2020-05-22", "Gamma")), nil, pairs{1: {11}, 2: {12}, 3: {13}}},
		{"other language, a week apart", list(numbered(1, 1, 1, "2020-05-01", "Eins"), numbered(2, 1, 2, "2020-05-08", "Zwei")),
			list(numbered(11, 1, 1, "2020-05-08", "One"), numbered(12, 1, 2, "2020-05-15", "Two")), nil, pairs{1: {11}, 2: {12}}},
		{"counted names, season cut elsewhere", list(numbered(1, 1, 13, "2020-04-01", "Episode 13")), list(numbered(11, 2, 1, "2020-04-01", "Episode 1")), nil, pairs{1: {11}}},
		{"specials with no day, numbers swapped", list(numbered(1, 0, 1, "", "Bloopers"), numbered(2, 0, 2, "", "Making of")),
			list(numbered(11, 0, 1, "", "Making of"), numbered(12, 0, 2, "", "Bloopers")), nil, pairs{1: {12}, 2: {11}}},
		{"a pair known before", list(numbered(1, 0, 3, "", "Making of")), list(numbered(11, 0, 9, "", "Behind the scenes")), map[int64]int64{1: 11}, pairs{1: {11}}},
		{"a wrong pair known before", list(numbered(8, 4, 8, "2007-11-15", "The Deposition")),
			list(numbered(1, 4, 8, "2007-10-18", "Money (2)"), numbered(2, 4, 12, "2007-11-15", "The Deposition")), map[int64]int64{8: 1}, pairs{8: {2}}},
		{"one name twice a day", list(numbered(1, 1, 1, "2020-01-01", "News"), numbered(2, 1, 2, "2020-01-01", "News")),
			list(numbered(11, 1, 1, "2020-01-01", "News"), numbered(12, 1, 2, "2020-01-01", "News")), nil, pairs{1: {11}, 2: {12}}},
		{"nothing there", list(numbered(1, 1, 1, "2020-01-01", "A")), nil, nil, pairs{}},
	} {
		if got := PairEpisodes(c.from, c.to, c.known); !maps.EqualFunc(got, c.want, slices.Equal[[]int64]) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestNumbersDiffer(t *testing.T) {
	here := []mediafiles.Item{numbered(1, 1, 1, "2020-01-01", "One"), numbered(2, 1, 2, "2020-01-08", "Two"), numbered(3, 1, 3, "2020-01-15", "Three")}
	for _, c := range []struct {
		name string
		old  []OldEpisode
		want bool
	}{
		{"the same", []OldEpisode{old(1, 1, "2020-01-01", "One"), old(1, 2, "2020-01-08", "Two")}, false},
		{"names in another language", []OldEpisode{old(1, 1, "2020-01-01", "Eins"), old(1, 2, "2020-01-08", "Zwei")}, false},
		{"shifted", []OldEpisode{old(1, 1, "2020-01-01", "One (1)"), old(1, 2, "2020-01-01", "One (2)"), old(1, 3, "2020-01-08", "Two")}, true},
		{"a double at the end", []OldEpisode{old(1, 3, "2020-01-15", "Three (1)"), old(1, 4, "2020-01-15", "Three (2)")}, false},
		{"one episode not listed here", []OldEpisode{old(1, 4, "2020-01-22", "Four")}, false},
		{"a season not listed here", []OldEpisode{old(2, 1, "2020-02-01", "A"), old(2, 2, "2020-02-02", "B"), old(2, 3, "2020-02-03", "C")}, true},
		{"still to air", []OldEpisode{old(2, 1, "2031-02-01", "A"), old(2, 2, "2031-02-02", "B"), old(2, 3, "2031-02-03", "C")}, false},
		{"specials", []OldEpisode{old(0, 1, "2020-02-01", "A")}, false},
		{"no list", nil, false},
	} {
		if got := NumbersDiffer(here, c.old, "2026-01-01"); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestOldNumbersHere(t *testing.T) {
	here := []mediafiles.Item{numbered(7, 4, 7, "2007-11-08", "Survivor Man"), numbered(8, 4, 8, "2007-11-15", "The Deposition"), numbered(12, 4, 12, "2008-05-01", "Did I Stutter?"), numbered(14, 4, 14, "2008-05-15", "Goodbye Toby")}
	all := []OldEpisode{old(4, 7, "2007-10-18", "Money (1)"), old(4, 12, "2007-11-15", "The Deposition"), old(4, 16, "2008-05-01", "Did I Stutter?"), old(4, 18, "2008-05-15", "Goodbye, Toby (1)"), old(4, 19, "2008-05-15", "Goodbye, Toby (2)")}
	for _, c := range []struct {
		name string
		all  []OldEpisode
		off  [][2]int
		want [][2]int
		open int
	}{
		{"another number", all, [][2]int{{4, 12}}, [][2]int{{4, 8}}, 0},
		{"half a double", all, [][2]int{{4, 18}}, nil, 0},
		{"all of a double", all, [][2]int{{4, 18}, {4, 19}}, [][2]int{{4, 14}}, 0},
		{"another episode's number", all, [][2]int{{4, 7}}, nil, 1},
		{"not in the list", all, [][2]int{{4, 7}, {9, 9}}, nil, 1},
		{"no air day in the old app", nil, [][2]int{{4, 7}}, [][2]int{{4, 7}}, 0},
	} {
		if got, open := OldNumbersHere(here, c.all, c.off); !slices.Equal(got, c.want) || open != c.open {
			t.Errorf("%s: %v open %d, want %v and %d", c.name, got, open, c.want, c.open)
		}
	}
}
