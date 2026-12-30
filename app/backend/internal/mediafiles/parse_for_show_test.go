package mediafiles

import (
	"fmt"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// risingShow has 12 episodes, 24 in season 2 "Rising" (running 13 to 36) and
// 12 in season 4 "2024", the first of which aired on 5 January 2024.
func risingShow() (TitleRef, []EpisodeRef) {
	var eps []EpisodeRef
	add := func(season, n int) {
		for e := 1; e <= n; e++ {
			eps = append(eps, EpisodeRef{ItemID: int64(season*100 + e), Season: season, Episode: e, Absolute: len(eps) + 1})
		}
	}
	add(1, 12)
	add(2, 24)
	add(4, 12)
	eps[36].AirDay = "2024-01-05"
	return TitleRef{ID: 1, Name: "Some Show", SeasonNames: map[int]string{2: "Rising", 4: "2024"}}, eps
}

func label(p releasename.Result) string {
	switch {
	case p.Show == nil:
		return "none"
	case p.Show.AirDate != "":
		return p.Show.AirDate
	case len(p.Show.Seasons) == 0:
		return fmt.Sprint("run ", p.Show.Absolute)
	}
	return fmt.Sprintf("S%d %v v%d", p.Show.Seasons[0], p.Show.Episodes, p.Fix+1)
}

func TestParseForShow(t *testing.T) {
	alias := []string{"Some Show Rising"}
	other := []TitleRef{{ID: 9, Name: "Some Show Rising", Kind: "show"}}
	for _, tc := range []struct {
		file         string
		aliases      []string
		others       []TitleRef
		want         string
		wantBySeason string // when the download counts by season; "" is the same
	}{
		{"Some Show Rising - 03 1080p", nil, nil, "S2 [3] v1", ""},
		{"Some Show Rising - 03v2 1080p", nil, nil, "S2 [3] v2", ""},
		{"Some Show Rising - E03V2 1080p", nil, nil, "S2 [3] v2", ""},
		{"Some Show Rising - 03 1080p", alias, nil, "S2 [3] v1", ""},
		{"Some Show Rising - 03 1080p", nil, other, "run [3]", ""},
		{"Some Show S01E05 1080p", nil, nil, "S1 [5] v1", ""},
		// 15 is episode 15 of the season and the running number of its third.
		{"Some Show Rising - 15 1080p", nil, nil, "run [15]", "S2 [15] v1"},
		{"Some Show Rising - 15 1080p", alias, nil, "run [15]", "S2 [15] v1"},
		// The season has no episode 30: a running number, or past its end when files count by season.
		{"Some Show Rising - 30 1080p", nil, nil, "run [30]", "S2 [30] v1"},
		{"Some Show Rising - 30 1080p", alias, nil, "run [30]", "S2 [30] v1"},
		// A season number with that episode in it stands; S00 always does.
		{"Some Show Rising S01E05 1080p", nil, nil, "S1 [5] v1", ""},
		{"Some Show Rising S01E05 1080p", alias, nil, "S1 [5] v1", ""},
		{"Some Show Rising S01E14 1080p", nil, nil, "S2 [14] v1", ""},
		{"Some Show Rising - S00E01 1080p", nil, nil, "S0 [1] v1", ""},
		{"Some.Show.2024.01.05.1080p.WEB-GRP", nil, nil, "2024-01-05", ""},
		// No season in the name: it is not the first one's.
		{"Some.Show.Rising.E03.1080p.WEB-GRP", nil, nil, "S2 [3] v1", ""},
		{"Some.Show.Rising.E03.1080p.WEB-GRP", alias, nil, "S2 [3] v1", ""},
		{"Some.Show.E03.1080p.WEB-GRP", nil, nil, "S1 [3] v1", ""},
		// A season the show does not have yet is not the one named.
		{"Some.Show.2024.S05E05.1080p.WEB-GRP", nil, nil, "S5 [5] v1", ""},
		{"Some Show Rising 2 (2021) 1080p", nil, nil, "none", ""},
	} {
		show, eps := risingShow()
		show.Aliases = tc.aliases
		for _, by := range []Numbering{NumberingUnsure, NumberingBySeason} {
			want := tc.want
			if by == NumberingBySeason && tc.wantBySeason != "" {
				want = tc.wantBySeason
			}
			if got := label(ParseForShow(tc.file, releasename.Hints{}, show, tc.others, OrderAired, eps, by)); got != want {
				t.Errorf("%q (aliases %v, numbering %v): read %s, want %s", tc.file, tc.aliases, by, got, want)
			}
		}
	}
	// A recap, and a second part with its own numbers, are no season's episode.
	show, eps := risingShow()
	for _, file := range []string{"[G] Some Show Rising - 03.5 1080p", "[G] Some Show Rising 2 - 05 1080p"} {
		if p := ParseForShow(file, releasename.Hints{}, show, nil, OrderAired, eps, NumberingBySeason); p.Show != nil && len(p.Show.Seasons) > 0 {
			t.Errorf("%q: read %s", file, label(p))
		}
	}
}

// Release names that number the seasons another way leave the season's name
// open to two readings, so the file is left as it stands.
func TestParseForShowOtherNumbering(t *testing.T) {
	show, eps := risingShow()
	for i := range eps {
		if eps[i].Season == 2 {
			eps[i].AltSeason, eps[i].AltEpisode = 3, eps[i].Episode
		}
		if eps[i].Season == 1 && eps[i].Episode > 6 {
			eps[i].AltSeason, eps[i].AltEpisode = 2, eps[i].Episode-6
		}
	}
	if got := label(ParseForShow("Some Show Rising - 03 1080p", releasename.Hints{}, show, nil, OrderAired, eps, NumberingBySeason)); got != "run [3]" {
		t.Fatal(got)
	}
	// Only the season has another number there, and the episode is the same.
	if got := label(ParseForShow("Some Show Rising - 08 1080p", releasename.Hints{}, show, nil, OrderAired, eps, NumberingBySeason)); got != "S2 [8] v1" {
		t.Fatal(got)
	}
}

// A name two seasons share says neither; of two names in a row the first counts.
func TestFindNamedSeasonIsTheSameEachTime(t *testing.T) {
	for range 50 {
		show := TitleRef{ID: 1, Name: "Some Show", Aliases: []string{"Some Show Rising"}, Kind: "show", SeasonNames: map[int]string{1: "Rising", 2: "Rising", 3: "Fallen"}}
		if ns, ok := findNamedSeason("Some Show Rising - 05", []TitleRef{show}); ok {
			t.Fatalf("seasons %v", ns.counts)
		}
		delete(show.SeasonNames, 1)
		if ns, ok := findNamedSeason("Some Show Rising Fallen - 05", []TitleRef{show}); !ok || ns.counts[0].season != 2 {
			t.Fatalf("seasons %v %v", ns.counts, ok)
		}
	}
}

func TestNumberingOf(t *testing.T) {
	names := func(from, to int) (out []string) {
		for n := from; n <= to; n++ {
			out = append(out, fmt.Sprintf("[G] Some Show Rising - %02d [1080p].mkv", n))
		}
		return out
	}
	ids := func(season, from, to int) (out []int64) {
		for n := from; n <= to; n++ {
			out = append(out, int64(season*100+n))
		}
		return out
	}
	whole := slices.Concat(ids(1, 1, 12), ids(2, 1, 24))
	for _, tc := range []struct {
		name   string
		files  []string
		wanted []int64
		want   Numbering
	}{
		{"the season from 1", names(1, 24), ids(2, 1, 24), NumberingBySeason},
		{"the season's second half", names(13, 24), ids(2, 13, 24), NumberingBySeason},
		{"the season from 1, only the start wanted", names(1, 24), ids(2, 1, 12), NumberingBySeason},
		{"the season from 1, one episode wanted", names(1, 24), ids(2, 5, 5), NumberingBySeason},
		{"the season from 1, all but the last wanted", names(1, 24), ids(2, 1, 23), NumberingBySeason},
		{"the season's middle by running number", names(13, 24), ids(2, 1, 12), NumberingByRunning},
		{"the season by running number", names(13, 36), ids(2, 1, 24), NumberingByRunning},
		{"by running number, only the end wanted", names(13, 36), ids(2, 13, 24), NumberingByRunning},
		{"the whole show by running number", names(1, 36), whole, NumberingByRunning},
		{"a run that ends inside the season", names(12, 24), whole, NumberingByRunning},
		{"one file wanted as the season's 15", names(15, 15), ids(2, 15, 15), NumberingBySeason},
		{"one file wanted as running number 15", names(15, 15), ids(2, 3, 3), NumberingByRunning},
		{"one file, both wanted", names(15, 15), ids(2, 1, 24), NumberingUnsure},
		{"a folder, nothing wanted", names(1, 24), nil, NumberingUnsure},
		{"a folder by running number, nothing wanted", names(1, 36), nil, NumberingByRunning},
	} {
		show, eps := risingShow()
		var wanted func(int64) bool
		if tc.wanted != nil {
			wanted = func(id int64) bool { return slices.Contains(tc.wanted, id) }
		}
		for _, counted := range []bool{true, false} { // the source gives running numbers, or not
			if !counted {
				for i := range eps {
					eps[i].Absolute = 0
				}
			}
			if got := NumberingOf(tc.files, show, nil, OrderAired, eps, wanted); got != tc.want {
				t.Errorf("%s (running numbers given: %v): %v, want %v", tc.name, counted, got, tc.want)
			}
		}
	}
}

// An episode found by the title in the name does not say the number is the
// season's: files 13 to 36 are running numbers.
func TestNumberingOfTitlesInTheNames(t *testing.T) {
	show, eps := risingShow()
	var files []string
	for i := range eps {
		eps[i].Name = fmt.Sprintf("Tale %d", eps[i].ItemID)
		if eps[i].Season == 2 {
			files = append(files, fmt.Sprintf("Some Show Rising %03d Tale %d.mkv", eps[i].Episode+12, eps[i].ItemID))
		}
	}
	if got := NumberingOf(files, show, nil, OrderAired, eps, func(id int64) bool { return id > 200 }); got != NumberingByRunning {
		t.Fatal(got)
	}
}

// The show's own name is never taken for "<other name> <season name>".
func TestParseForShowOwnName(t *testing.T) {
	show, eps := risingShow()
	show.Name, show.Aliases = "Some Show Rising", []string{"Some Show"}
	if got := label(ParseForShow("Some Show Rising - 03 1080p", releasename.Hints{}, show, nil, OrderAired, eps, NumberingUnsure)); got != "run [3]" {
		t.Fatal(got)
	}
}

func TestParseForLibraryNumberForms(t *testing.T) {
	for file, want := range map[string]string{
		"Some.Show.Rising.03.4K.WEB-G":      "S2 [3] v1",
		"Some.Show.Rising.42V2.1080p.WEB-G": "S2 [42] v2",
		"Some Show Rising 3v3 Match 1080p":  "S2 [] v1",
		"Some Show Rising - 01 3v3 1080p":   "S2 [1] v1",
		"Some Show Rising 1-3v2 1080p":      "S2 [1 2 3] v1",
		"Some.Show.Rising.03.7th.Heaven":    "S2 [3] v1",
		"Some Show Résumé - 03 1080p":       "S5 [3] v1",
	} {
		show, _ := risingShow()
		show.SeasonNames[5] = "Resume"
		show.Kind = "show"
		if got := label(ParseForLibrary(file, releasename.Hints{Show: true}, []TitleRef{show})); got != want {
			t.Errorf("%q: read %s, want %s", file, got, want)
		}
	}
}

// "Ep 05" and "Episode 42v2" after a season's name are an episode of it, however they are written; "Ep 05" is not the whole season.
func TestParseForLibraryEpisodeWordAfterTheSeasonName(t *testing.T) {
	lib := []TitleRef{{ID: 1, Name: "Bleach", Kind: "show", SeasonNames: map[int]string{17: "Thousand-Year Blood War"}}}
	for _, tc := range []struct {
		after string
		eps   []int
		fix   int
	}{
		{"Episode 42", []int{42}, 0}, {"Episode 42v2", []int{42}, 1}, {"episode 42v2", []int{42}, 1}, {"Ep 05", []int{5}, 0},
		{"EP05v2", []int{5}, 1}, {"Episodes 1-3", []int{1, 2, 3}, 0}, {"Extras", nil, 0},
	} {
		p := ParseForLibrary("Bleach Thousand-Year Blood War "+tc.after+" 1080p WEB", releasename.Hints{Show: true}, lib)
		if p.Show == nil || !slices.Equal(p.Show.Seasons, []int{17}) || !slices.Equal(p.Show.Episodes, tc.eps) || p.Fix != tc.fix {
			t.Errorf("%q: %+v, fix %d; want season 17, episodes %v, fix %d", tc.after, p.Show, p.Fix, tc.eps, tc.fix)
		}
	}
}
