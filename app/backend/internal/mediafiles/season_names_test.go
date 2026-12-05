package mediafiles

import (
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

func TestRealSeasonName(t *testing.T) {
	for name, want := range map[string]bool{
		"Rising": true, "Part 2": true, "The Fall": true,
		"": false, "  ": false, "Season 2": false, "season 12": false, "Series 3": false, "Specials": false, "Extras": false,
	} {
		if got := RealSeasonName(name); got != want {
			t.Errorf("RealSeasonName(%q) = %v, want %v", name, got, want)
		}
	}
}

func seasonShow() []TitleRef {
	return []TitleRef{{ID: 1, Name: "Some Show", Kind: "show", SeasonNames: map[int]string{2: "Rising", 3: "Fallen"}}}
}

func TestParseForLibraryReadsSeasonNames(t *testing.T) {
	tests := []struct {
		name     string
		release  string
		season   int
		episodes []int // nil: whole season
		absolute []int
		pack     bool
	}{
		{"whole season by name", "Some Show Rising (1080p) [BluRay] [Group]", 2, nil, nil, true},
		{"group tag and complete range", "[Grp] Some Show Rising 1-6 Complete (Dual Audio) [BDRip 1080p x265]", 2, []int{1, 2, 3, 4, 5, 6}, nil, false},
		{"tilde range", "[Grp] Some Show Rising - 01 ~ 06 [1080p][Multiple Subtitle]", 2, []int{1, 2, 3, 4, 5, 6}, nil, false},
		{"spaced range", "Some Show Fallen  01   03 (1080p)[Multiple Subtitle]", 3, []int{1, 2, 3}, nil, false},
		{"a wrong S01 follows the name", "Some Show Fallen S01E04 Title 1080p WEB DL H 264 GRP", 3, []int{4}, nil, false},
		{"single episode", "Some Show Rising - 03 1080p WEB-DL", 2, []int{3}, nil, false},
		{"lower case and dots", "some.show.rising.S01E02.1080p.WEB-DL-GRP", 2, []int{2}, nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := ParseForLibrary(tc.release, releasename.Hints{Show: true}, seasonShow())
			if p.Original != tc.release {
				t.Errorf("Original = %q", p.Original)
			}
			if p.Show == nil || !slices.Equal(p.Show.Seasons, []int{tc.season}) || !slices.Equal(p.Show.Episodes, tc.episodes) {
				t.Fatalf("read %+v, want season %d episodes %v", p.Show, tc.season, tc.episodes)
			}
			if m := MatchRelease(p, seasonShow()); m.Title == nil || m.Title.ID != 1 {
				t.Errorf("matched %+v (%s)", m.Title, m.Detail)
			}
		})
	}
}

func TestParseForLibraryLeavesOtherNamesAlone(t *testing.T) {
	lib := seasonShow()
	for _, name := range []string{
		"Some Show Alternative 1-6 1080p", // no season of the show has that name
		"Some Show S02E03 1080p",          // already numbered
		"Other Show Rising 1-6 1080p",     // not this show
		"Rising Some Show 1-6 1080p",      // the season name must follow the show name
		"Some Show and Rising 1-6 1080p",  // other words in between
		"Some Show Season 2 1080p",        // "Season 2" is no name
	} {
		got := ParseForLibrary(name, releasename.Hints{Show: true}, lib)
		want := releasename.Parse(name, releasename.Hints{Show: true})
		if got.Title.Value != want.Title.Value || (got.Show == nil) != (want.Show == nil) || got.Show != nil && !slices.Equal(got.Show.Seasons, want.Show.Seasons) {
			t.Errorf("%q was read as %q %+v, want it left as %q %+v", name, got.Title.Value, got.Show, want.Title.Value, want.Show)
		}
	}
	// Without the Show hint (a movie reading) nothing is rewritten.
	if p := ParseForLibrary("Some Show Rising 1-6", releasename.Hints{}, lib); p.IsShow() {
		t.Errorf("read as a show without the hint: %+v", p.Show)
	}
}

func TestParseForLibraryLongerNameWins(t *testing.T) {
	lib := []TitleRef{{ID: 1, Name: "Some Show", Kind: "show", SeasonNames: map[int]string{2: "Rising", 3: "Rising Sun"}}}
	p := ParseForLibrary("Some Show Rising Sun 01-03 1080p", releasename.Hints{Show: true}, lib)
	if p.Show == nil || !slices.Equal(p.Show.Seasons, []int{3}) || !slices.Equal(p.Show.Episodes, []int{1, 2, 3}) {
		t.Fatalf("read %+v", p.Show)
	}
}

func TestSeasonNamesOf(t *testing.T) {
	n := func(i int) *int { return &i }
	got := SeasonNamesOf([]Part{
		{Kind: "season", Number: n(1), Name: "Season 1"}, {Kind: "season", Number: n(2), Name: "Rising"},
		{Kind: "season", Number: n(0), Name: "Specials"}, {Kind: "album", Number: n(3), Name: "Fallen"},
	})
	if len(got) != 1 || got[2] != "Rising" {
		t.Errorf("got %v", got)
	}
}

func TestParseForLibraryBackwardsRangeLeftAlone(t *testing.T) {
	lib := []TitleRef{{ID: 1, Name: "Some Show", Kind: "show", SeasonNames: map[int]string{2: "Rising"}}}
	p := ParseForLibrary("Some Show Rising 6-1 1080p", releasename.Hints{Show: true}, lib)
	if p.Show != nil && slices.Equal(p.Show.Seasons, []int{2}) {
		t.Fatalf("a backwards range was read as season 2: %+v", p.Show)
	}
}
