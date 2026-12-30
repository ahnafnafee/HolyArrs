package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

func parseShow(n string) releasename.Result {
	return releasename.Parse(n, releasename.Hints{Show: true})
}

// Numbers a release name uses win over stored ones over the whole list: two
// episodes whose named numbers swap with each other's stored ones must not
// hand S01E05 to the one listed first.
func TestMatchEpisodesNamedNumbersWinOverStored(t *testing.T) {
	eps := []EpisodeRef{
		{ItemID: 5, Season: 1, Episode: 5, AltSeason: 1, AltEpisode: 6},
		{ItemID: 6, Season: 1, Episode: 6, AltSeason: 1, AltEpisode: 5},
	}
	got, _ := MatchEpisodes(parseShow("Show.S01E05.1080p.WEB-DL-GRP"), "aired", eps)
	if len(got) != 1 || got[0].ItemID != 6 {
		t.Fatalf("S01E05 attached to %+v, want item 6 (named S01E05)", got)
	}
}

// A release that lists two numbers of one episode holds it once, whichever
// provider's numbers are in the name.
func TestMatchEpisodesNeverHoldsAnEpisodeTwice(t *testing.T) {
	for _, c := range []struct {
		name string
		eps  []EpisodeRef
		want []int64
	}{
		{"The.Office.S04E14E15.1080p.WEB-DL-GRP", []EpisodeRef{
			{ItemID: 14, Season: 4, Episode: 14, Alias: EpisodeAlias{Season: 4, Episode: 14, Through: 15}},
			{ItemID: 15, Season: 4, Episode: 15},
		}, []int64{14, 15}},
		// TVDB counts a two-parter twice, TMDB once.
		{"Show.S01E09E10.1080p.WEB-DL-GRP", []EpisodeRef{
			{ItemID: 8, Season: 1, Episode: 8},
			{ItemID: 9, Season: 1, Episode: 9, Alias: EpisodeAlias{Season: 1, Episode: 9, Through: 10}},
		}, []int64{9}},
	} {
		got, why := MatchEpisodes(parseShow(c.name), "aired", c.eps)
		var ids []int64
		for _, e := range got {
			ids = append(ids, e.ItemID)
		}
		if why != "" || len(ids) != len(c.want) {
			t.Fatalf("%s: got %v why=%q, want %v", c.name, ids, why, c.want)
		}
		for i := range ids {
			if ids[i] != c.want[i] {
				t.Fatalf("%s: got %v, want %v", c.name, ids, c.want)
			}
		}
	}
}

// An episode's own number beats another episode's alias, in either list
// order; an alias names an episode only when no number does.
func TestMatchEpisodesOwnNumberBeatsAlias(t *testing.T) {
	carrier := EpisodeRef{ItemID: 24, Season: 1, Episode: 24, Alias: EpisodeAlias{Season: 2, Episode: 1}}
	owner := EpisodeRef{ItemID: 21, Season: 2, Episode: 1}
	for name, eps := range map[string][]EpisodeRef{"alias first": {carrier, owner}, "owner first": {owner, carrier}} {
		got, _ := MatchEpisodes(parseShow("Show.S02E01.1080p.WEB-DL-GRP"), "aired", eps)
		if len(got) != 1 || got[0].ItemID != 21 {
			t.Errorf("%s: S02E01 attached to %+v, want item 21 whose own number it is", name, got)
		}
	}
	got, why := MatchEpisodes(parseShow("Show.S08E21.1080p.WEB-DL-GRP"), "aired", []EpisodeRef{owner, {ItemID: 7, Season: 0, Episode: 19, Alias: EpisodeAlias{Season: 8, Episode: 21}}})
	if why != "" || len(got) != 1 || got[0].ItemID != 7 {
		t.Fatalf("an alias alone must name its episode: %+v %q", got, why)
	}
}

// An episode found by an alias number is found by its number, not by its
// name.
func TestByNameFalseForAliasMatch(t *testing.T) {
	e := EpisodeRef{ItemID: 14, Season: 0, Episode: 19, Alias: EpisodeAlias{Season: 4, Episode: 15}}
	p := parseShow("The.Office.S04E15.Money.1080p.WEB-DL-GRP")
	got, _ := MatchEpisodes(p, "aired", []EpisodeRef{e})
	if len(got) != 1 {
		t.Fatalf("did not match: %+v", got)
	}
	if ByName(p, got[0]) {
		t.Fatal("ByName is true for an episode matched by an alias number")
	}
}

// A run past the end of a season counts an alias as a number the show has:
// E10 named by E9's alias is not an unknown number past the finale.
func TestMatchRunCountsAliasesAsEpisodesTheShowHas(t *testing.T) {
	eps := []EpisodeRef{
		{ItemID: 8, Season: 1, Episode: 8},
		{ItemID: 9, Season: 1, Episode: 9, Alias: EpisodeAlias{Season: 1, Episode: 9, Through: 10}},
	}
	got, past, why := MatchRun(parseShow("Show.S01E09E10.1080p.WEB-DL-GRP"), "aired", eps)
	if why != "" || len(got) != 1 || got[0].ItemID != 9 || past != "" {
		t.Fatalf("got=%+v past=%q why=%q: want item 9 once and no past-end", got, past, why)
	}
	// E10 and E11 are both named by aliases of the last episodes: a gap of
	// one past the end must not be waved through when an alias already
	// holds a later number.
	eps = []EpisodeRef{
		{ItemID: 8, Season: 1, Episode: 8},
		{ItemID: 9, Season: 1, Episode: 9, Alias: EpisodeAlias{Season: 1, Episode: 11}},
	}
	if got, past, why := MatchRun(parseShow("Show.S01E09E10.1080p.WEB-DL-GRP"), "aired", eps); why == "" {
		t.Fatalf("E10 is not past the end when an alias holds E11: got=%+v past=%q", got, past)
	}
}

// Half of an episode the other app lists in parts is not the episode: only a
// release that names every part is, whichever numbers the parts have.
func TestMatchEpisodesHalfIsNotTheEpisode(t *testing.T) {
	eps := []EpisodeRef{
		{ItemID: 13, Season: 4, Episode: 13},
		{ItemID: 14, Season: 4, Episode: 14, Alias: EpisodeAlias{Season: 4, Episode: 14, Through: 15}},
		// Neither part has the episode's own number.
		{ItemID: 24, Season: 7, Episode: 24, Alias: EpisodeAlias{Season: 7, Episode: 25, Through: 26}},
		{ItemID: 30, Season: 8, Episode: 1, Alias: EpisodeAlias{Season: 8, Episode: 2, Through: 4}},
	}
	for name, want := range map[string]int64{
		"Show.S04E14.1080p.WEB-DL-GRP":       14,
		"Show.S04E15.1080p.WEB-DL-GRP":       0,
		"Show.S04E14E15.1080p.WEB-DL-GRP":    14,
		"Show.S04E15E16.1080p.WEB-DL-GRP":    0,
		"Show.S07E25.1080p.WEB-DL-GRP":       0,
		"Show.S07E26.1080p.WEB-DL-GRP":       0,
		"Show.S07E25E26.1080p.WEB-DL-GRP":    24,
		"Show.S08E02E03.1080p.WEB-DL-GRP":    0,
		"Show.S08E02E03E04.1080p.WEB-DL-GRP": 30,
		"Show.S04E13E14E15.1080p.WEB-DL-GRP": 13,
	} {
		p := parseShow(name)
		got, _, why := MatchRun(p, "aired", eps)
		if want == 0 && (len(got) > 0 || why == "") {
			t.Errorf("%s: held %+v, want nothing", name, got)
		}
		if want != 0 && (why != "" || len(got) == 0 || got[0].ItemID != want) {
			t.Errorf("%s: got %+v %q, want item %d", name, got, why, want)
		}
	}
}

// An episode with no alias never matches by one: the empty alias is no S00E00.
func TestMatchEpisodesNoAliasNamesNothing(t *testing.T) {
	if got, why := MatchEpisodes(parseShow("Show.S00E00.1080p.WEB-DL-GRP"), "aired", []EpisodeRef{{ItemID: 1, Season: 1, Episode: 1}}); why == "" {
		t.Fatalf("S00E00 matched %+v", got)
	}
}

// The episode's name in a file does not make half of it the whole: the number
// says which part it is. A name still finds the episode when its number says
// nothing, and beside the episode's own number.
func TestMatchEpisodesNamedHalf(t *testing.T) {
	eps := []EpisodeRef{{ItemID: 14, Season: 4, Episode: 14, Name: "Goodbye Toby", Alias: EpisodeAlias{Season: 4, Episode: 18, Through: 19}}}
	for name, want := range map[string]int{
		"The.Office.S04E18.Goodbye.Toby.Part.1.1080p.WEB-DL-GRP": 0,
		"The.Office.S04E19.Goodbye.Toby.Part.2.1080p.WEB-DL-GRP": 0,
		"The.Office.S04E18E19.Goodbye.Toby.1080p.WEB-DL-GRP":     1,
		"The.Office.S04E14.Goodbye.Toby.1080p.WEB-DL-GRP":        1,
		"The.Office.S04E25.Goodbye.Toby.1080p.WEB-DL-GRP":        1,
	} {
		if got, _, why := MatchRun(parseShow(name), "aired", eps); len(got) != want {
			t.Errorf("%s: %+v %q, want %d", name, got, why, want)
		}
	}
}
