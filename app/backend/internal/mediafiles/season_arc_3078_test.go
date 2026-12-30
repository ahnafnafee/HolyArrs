package mediafiles

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// arcs is the reporter's show: seasons of 6, 13, 11 and 8 episodes, with two
// arcs that each run over two seasons.
func arcs() (TitleRef, []EpisodeRef) {
	t := TitleRef{ID: 2, Name: "Super Dragon Ball Heroes", Kind: "show"}
	part := func(n int, name string, w ...SeasonWord) Part { p := season(n, name); p.OtherNames = w; return p }
	t.NameSeasons([]Part{
		part(1, "Prison Planet Arc", SeasonWord{"Universe Mission", 0}), part(2, "Universal Conflict Arc", SeasonWord{"Universe Mission", 7}),
		part(3, "Universe Creation Arc", SeasonWord{"Big Bang Mission", 0}), part(4, "New Space-Time War Arc", SeasonWord{"Big Bang Mission", 12})})
	var eps []EpisodeRef
	for s, n := range []int{6, 13, 11, 8} {
		for e := 1; e <= n; e++ {
			eps = append(eps, EpisodeRef{ItemID: int64(len(eps) + 1), Season: s + 1, Episode: e, Absolute: len(eps) + 1})
		}
	}
	return t, eps
}

func labels(eps []EpisodeRef) string {
	var out []string
	for _, e := range eps {
		out = append(out, e.Label())
	}
	return strings.Join(out, " ")
}

func TestArcOverTwoSeasons3078(t *testing.T) {
	show, eps := arcs()
	t.Run("names of the seasons only", func(t *testing.T) { arcReads(t, show, eps) })
	show.Aliases = []string{show.Name + ": Big Bang Mission", show.Name + " Universe Mission"}
	t.Run("also names of the show", func(t *testing.T) { arcReads(t, show, eps) })

	const s = "Super Dragon Ball Heroes "
	show, _ = arcs()
	// The whole arc is both seasons; without the first one's name it is not known.
	lib := []TitleRef{show}
	for rest, want := range map[string][]int{"": {3, 4}, "S03 ": {3}, "Season 4 ": {4}} {
		if p := ParseForLibrary("[Desu] "+s+"Big Bang Mission "+rest+"[1080p]", releasename.Hints{Show: true}, lib); p.Show == nil || !slices.Equal(p.Show.Seasons, want) {
			t.Errorf("whole arc %q: %+v", rest, p.Show)
		}
	}
	// Other leftovers after the name are not the whole arc, nor the show's own
	// numbers.
	for _, rest := range []string{"[05]", "(05)", "1x05", "E12E13", "Final - 05", "OVA - 01", "SP1", "(01-11)", "(12-19)", "2020-02-23"} {
		name := "[Desu] " + s + "Big Bang Mission " + rest + " [1080p]"
		if p := ParseForLibrary(name, releasename.Hints{Show: true}, lib); MatchTitle(p, lib).Title != nil {
			t.Errorf("%s: read as %+v", name, p.Show)
		}
		if found, _ := MatchEpisodes(ParseForShow(name+".mkv", releasename.Hints{}, show, nil, OrderAired, eps, NumberingUnsure), OrderAired, eps); len(found) > 0 {
			t.Errorf("file %s: %s", name, labels(found))
		}
	}
	delete(lib[0].SeasonWords, 3)
	for _, name := range []string{"[Desu] " + s + "Big Bang Mission [1080p]", "[Desu] " + s + "Big Bang Mission - 05 [1080p]"} {
		if p := ParseForLibrary(name, releasename.Hints{Show: true}, lib); MatchTitle(p, lib).Title != nil {
			t.Errorf("%s: read as %+v", name, p.Show)
		}
	}
}

func arcReads(t *testing.T, show TitleRef, eps []EpisodeRef) {
	const s = "Super Dragon Ball Heroes "
	for name, want := range map[string]string{
		"[Desu is dead] " + s + "Big Bang Mission Episode 5 (SDBH Episode 25) [1080p]": "S03E05",
		"[Desu] " + s + "Big Bang Mission - 11 [1080p]":                                "S03E11",
		"[Desu] " + s + "Big Bang Mission - 12v2 [1080p]":                              "S04E01",
		"[Desu] " + s + "Big Bang Mission-19 [1080p]":                                  "S04E08",
		"[Desu] " + s + "Big Bang Mission - 20 [1080p]":                                "", // past the end
		"[Desu] " + s + "Big Bang Mission 12-14 [1080p]":                               "S04E01 S04E02 S04E03",
		"[Desu] " + s + "Big Bang Mission 11-12 [1080p]":                               "", // over two seasons
		"[Desu] " + s + "Big Bang Mission S04E01 [1080p]":                              "S04E01",
		"[Desu] " + s + "Big Bang Mission S01E12 [1080p]":                              "S04E01",
		"[Desu] " + s + "Big Bang Mission S01E12E13 [1080p]":                           "",
		"[Desu] " + s + "Big Bang Mission S05E01 [1080p]":                              "",
		"[Desu] " + s + "Big Bang Mission - 3rd Season 01 [1080p]":                     "",
		"[Desu] " + s + "Big Bang Mission S5 - 05 [1080p]":                             "",
		"[Desu] " + s + "Big Bang Mission S4 - 01 [1080p]":                             "S04E01",
		"[Desu] " + s + "Big Bang Mission E12-E13 [1080p]":                             "S04E01 S04E02",
		"[Desu] " + s + "Big Bang Mission E05-E07 [1080p]":                             "S03E05 S03E06 S03E07",
		"[Desu] " + s + "Universe Mission - 09 [1080p]":                                "S02E03",
		"[Desu] " + s + "Universe Mission-01~06 [1080p]":                               "S01E01 S01E02 S01E03 S01E04 S01E05 S01E06",
	} {
		lib := []TitleRef{show}
		p := ParseForLibrary(name, releasename.Hints{Show: true}, lib)
		var found []EpisodeRef
		if MatchTitle(p, lib).Title != nil {
			found, _ = MatchEpisodes(p, OrderAired, eps)
		}
		if got := labels(found); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		// A file of the name is the same episode, however the others count.
		for _, by := range []Numbering{NumberingUnsure, NumberingBySeason, NumberingByRunning} {
			found, _ := MatchEpisodes(ParseForShow(name+".mkv", releasename.Hints{}, show, nil, OrderAired, eps, by), OrderAired, eps)
			if got := labels(found); got != want {
				t.Errorf("file %s, numbering %d: %q, want %q", name, by, got, want)
			}
		}
	}
}

// A season number that is not the named season's is left alone when a person
// gave the name; a name of the details source still wins over it.
func TestSeasonMarkAfterName3078(t *testing.T) {
	show := heroes()
	for name, want := range map[string]int{
		"Super Dragon Ball Heroes Big Bang Mission S04E01 1080p":      0,
		"Super Dragon Ball Heroes Big Bang Mission S01E05 1080p":      3,
		"Super Dragon Ball Heroes Big Bang Mission S5 - 05 1080p":     0,
		"Super Dragon Ball Heroes Big Bang Mission S05 - 05 1080p":    0,
		"Super Dragon Ball Heroes Big Bang Mission S1 - 05 1080p":     3,
		"Super Dragon Ball Heroes Big Bang Mission S03E05 1080p":      3,
		"Super Dragon Ball Heroes Universe Creation Arc S02E05 1080p": 3,
	} {
		lib := []TitleRef{show}
		p, got := ParseForLibrary(name, releasename.Hints{Show: true}, lib), 0
		if MatchTitle(p, lib).Title != nil {
			got = p.Show.Seasons[0]
		}
		if got != want {
			t.Errorf("%s: season %d, want %d", name, got, want)
		}
	}
}

// A name that gives the season's number as well means the same episode in a
// search and as a file, also when release names number the season another way:
// that season's own.
func TestSeasonNumberAndName3078(t *testing.T) {
	typed, eps := arcs()
	for i := range eps {
		switch e := &eps[i]; {
		case e.Season == 2 && e.Episode > 7:
			e.AltSeason, e.AltEpisode = 3, e.Episode-7
		case e.Season > 2:
			e.AltSeason, e.AltEpisode = e.Season+1, e.Episode
		}
	}
	source := TitleRef{ID: 2, Name: typed.Name, Kind: "show"}
	source.NameSeasons([]Part{season(3, typed.Name+": Big Bang Mission")})
	for what, show := range map[string]TitleRef{"typed": typed, "source": source} {
		for _, number := range []string{"S03E05", "S04E05"} { // the show's number, and release names' one
			if what == "typed" && number == "S04E05" {
				continue // season 4 has the name too
			}
			name := "Super Dragon Ball Heroes Big Bang Mission " + number + " 1080p"
			search, _ := MatchEpisodes(ParseForLibrary(name, releasename.Hints{Show: true}, []TitleRef{show}), OrderAired, eps)
			file, _ := MatchEpisodes(ParseForShow(name+".mkv", releasename.Hints{}, show, nil, OrderAired, eps, NumberingUnsure), OrderAired, eps)
			if labels(search) != "S03E05" || labels(file) != "S03E05" {
				t.Errorf("%s name, %s: search %q, file %q", what, number, labels(search), labels(file))
			}
		}
	}
}

// Part of a season, or another season's number, is not the whole season.
func TestNotTheWholeSeason3078(t *testing.T) {
	show := TitleRef{ID: 1, Name: "Some Show", Kind: "show"}
	show.NameSeasons([]Part{season(1, "Season 1"), season(4, "Some Show: The Final Season")})
	lib := []TitleRef{show}
	for rest, want := range map[string]bool{"[1080p]": true, "S04 [1080p]": true, "S01 [1080p]": true, "[Batch] [1080p]": true,
		"Part 2 [1080p]": false, "Part 2 - 05 [1080p]": false, "Cour 2 [1080p]": false, "- Act 2 [1080p]": false, "Part II [1080p]": false, "Part Two [1080p]": false, "2nd Cour [1080p]": false, "NCOP1 [1080p]": false, "Specials [1080p]": false, "Bonus Features [1080p]": false, "(05-08) [1080p]": false, "#12 [1080p]": false, "S05 [1080p]": false, "Season 5 [1080p]": false,
		"(05) [1080p]": false, "[02v2] [1080p]": false, "No.02 [1080p]": false, "OVA [1080p]": false, "Special [1080p]": false, "The Final Chapters Special 1 [1080p]": false, "Soundtrack [FLAC]": false, "Vol.2 [1080p]": false, "S06 [1080p]": true} { // releases call it season 6
		p := ParseForLibrary("[Grp] Some Show The Final Season "+rest, releasename.Hints{Show: true}, lib)
		found, _ := MatchEpisodes(p, OrderAired, []EpisodeRef{{Season: 1, Episode: 1}, {Season: 4, Episode: 1, AltSeason: 6, AltEpisode: 1}, {Season: 5, Episode: 1}})
		if got := MatchTitle(p, lib).Title != nil && labels(found) == "S04E01"; got != want {
			t.Errorf("%s: read %v as %+v", rest, got, p.Show)
		}
	}
}

// A season by its running numbers is read when they can't be its own.
func TestSeasonByRunningNumbers3078(t *testing.T) {
	show := TitleRef{ID: 1, Name: "Some Show", Kind: "show", SeasonNames: map[int]string{2: "Sky Island", 3: "Rising"}}
	var eps []EpisodeRef
	for s, n := range []int{20, 24, 12} {
		for e := 1; e <= n; e++ {
			eps = append(eps, EpisodeRef{Season: s + 1, Episode: e, Absolute: len(eps) + 1})
		}
	}
	for name, want := range map[string]int{"Rising (45-56)": 12, "Rising (045-050)": 6, "Rising (Episodes 45-56)": 12, "Rising (40-56)": 0, "Rising (05-08)": 0, "Rising (01-12)": 12, "Rising (Episodes 1-6)": 6, "Rising Eps 7-12": 6, "Rising (50-60)": 0,
		"Sky Island (25-44)": 20, "Sky Island (21-44)": 0} { // 21 to 24 may be its own
		found, _ := MatchEpisodes(ParseForLibrary("[Grp] Some Show "+name+" [1080p]", releasename.Hints{Show: true}, []TitleRef{show}), OrderAired, eps)
		if len(found) != want {
			t.Errorf("%s: %s", name, labels(found))
		}
		if strings.Contains(name, "(45") {
			p := ParseForLibrary("Some.Show.Rising.(45-56).1080p.WEB-GRP", releasename.Hints{Show: true}, []TitleRef{show})
			if found, _ := MatchEpisodes(p, OrderAired, eps); len(found) != 12 || p.Group.Value != "GRP" {
				t.Errorf("with no group in front: %s, group %q", labels(found), p.Group.Value)
			}
		}
	}
}

// "- Act 2" is a season's name when the show has a season called so.
func TestSeasonCalledAct3078(t *testing.T) {
	var eps []EpisodeRef
	for i := range 6 {
		eps = append(eps, EpisodeRef{ItemID: int64(i + 1), Season: i/3 + 1, Episode: i%3 + 1})
	}
	for what, part := range map[string]Part{"source": season(2, "Act 2"), "typed": season(2, "Season 2", "Act 2"), "none": season(2, "Season 2")} {
		show := TitleRef{ID: 1, Name: "Some Show", Kind: "show"}
		show.NameSeasons([]Part{part})
		for name, want := range map[string]string{"[Grp] Some Show - Act 2 [1080p]": "S02E01 S02E02 S02E03", "[Grp] Some Show - Act 2 - 03 [1080p]": "S02E03"} {
			if what == "none" {
				if want = "S01E02"; strings.Contains(name, "03") {
					continue
				}
			}
			search, _ := MatchEpisodes(ParseForLibrary(name, releasename.Hints{Show: true}, []TitleRef{show}), OrderAired, eps)
			file, _ := MatchEpisodes(ParseForShow(name+".mkv", releasename.Hints{}, show, nil, OrderAired, eps, NumberingBySeason), OrderAired, eps)
			if labels(search) != want || labels(file) != want {
				t.Errorf("%s, %s: search %q, file %q, want %q", what, name, labels(search), labels(file), want)
			}
		}
	}
}

func TestPastTheEnd3078(t *testing.T) {
	list := func(seasons ...int) (out []EpisodeRef) {
		for s, n := range seasons {
			for e := 1; e <= n; e++ {
				out = append(out, EpisodeRef{Season: s + 1, Episode: e, AirDay: fmt.Sprintf("19%02d-01-%02d", 91+s, e)})
			}
		}
		return out
	}
	long := list(20, 26)
	for i := range long {
		long[i].Absolute = i + 1
	}
	if p := releasename.Parse("[G] Show - 08 [1080p]", releasename.Hints{Show: true}); PastTheEnd(p, long[7:8], long, append(list(6), EpisodeRef{Episode: 1}, EpisodeRef{Episode: 2})) || !PastTheEnd(p, long[7:8], long, list(6)) {
		t.Error("specials numbered on from the last episode")
	}
	for _, c := range []struct {
		name  string
		other []EpisodeRef
		want  bool
	}{
		{"Show.S02E05.1080p.WEB-JOD", list(6), true},
		{"Show.S02.1080p.WEB-JOD", list(6), true},
		{"Show.S01E06.1080p.WEB-JOD", list(6), false},
		{"Show.S01E07.1080p.WEB-JOD", list(6), true},
		{"Show.S01.1080p.WEB-JOD", list(6), false},
		{"Show.S02E05.1080p.WEB-JOD", list(2, 2, 2), true},
		{"Show.S02E05.1080p.WEB-JOD", list(2, 6), false}, // it has that episode itself
		{"Show.S02.1080p.WEB-JOD", list(2, 6), false},
		{"Show.S02E05.1080p.WEB-JOD", list(30), false}, // the other may well be released in two seasons
		{"Show.S02E05.1080p.WEB-JOD", nil, false},      // its episodes are not known
		{"Show.S09E05.1080p.WEB-JOD", list(6), false},  // not this show's either
		{"Show.1992.01.05.1080p.WEB-JOD", list(6), true},
	} {
		p := releasename.Parse(c.name, releasename.Hints{Show: true})
		found, _ := MatchEpisodes(p, OrderAired, long)
		if got := PastTheEnd(p, found, long, c.other); got != c.want {
			t.Errorf("%s beside %d episodes: %v", c.name, len(c.other), got)
		}
	}
}

// Files of a pack that release names number another way are the season's own
// when only those were grabbed.
func TestNamedSeasonNumberedAnotherWay3078(t *testing.T) {
	show := TitleRef{ID: 1, Name: "Some Show", Kind: "show", SeasonNames: map[int]string{2: "Rising"}}
	var eps []EpisodeRef
	for i := 1; i <= 24; i++ {
		e := EpisodeRef{ItemID: int64(i), Season: 1, Episode: i, Absolute: i}
		if i > 12 {
			e.AltSeason, e.AltEpisode = 2, i-12
		}
		eps = append(eps, e)
	}
	for i := 1; i <= 12; i++ {
		eps = append(eps, EpisodeRef{ItemID: int64(100 + i), Season: 2, Episode: i, Absolute: 24 + i, AltSeason: 3, AltEpisode: i})
	}
	var files []string
	for i := 1; i <= 12; i++ {
		files = append(files, fmt.Sprintf("[G] Some Show Rising - %02d [1080p].mkv", i))
	}
	for what, c := range map[string]struct {
		wanted func(int64) bool
		want   string
	}{
		"the season":       {func(id int64) bool { return id > 100 }, "S02E05"},
		"the other count":  {func(id int64) bool { return id > 12 && id <= 24 }, ""},
		"the whole show":   {func(int64) bool { return true }, ""},
		"nothing is known": {nil, ""},
	} {
		by := NumberingOf(files, show, nil, OrderAired, eps, c.wanted)
		p := ParseForShow(files[4], releasename.Hints{}, show, nil, OrderAired, eps, by)
		got := ""
		if MatchTitle(p, []TitleRef{show}).Title != nil {
			found, _ := MatchEpisodes(p, OrderAired, eps)
			got = labels(found)
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", what, got, c.want)
		}
	}
}

func TestEpisodeNamed3078(t *testing.T) {
	eps := []EpisodeRef{
		{Season: 2, Episode: 1, Name: "Flash! Two Sword Style"}, {Season: 2, Episode: 2, Name: "On the East Sea Road"}, {Season: 2, Episode: 3, Name: "TBA"},
		{Season: 2, Episode: 4, Name: "アナ×デ×ワナ"}, {Season: 2, Episode: 5, Name: "Episodio 5"}, {Season: 2, Episode: 6, Name: "For the Title of Strongest: Aoshi's New Conflict"},
		{Season: 2, Episode: 7, Name: "Change Tears to Courage"},
	}
	for name, want := range map[string]NamedEpisode{
		"Show.S02E02.On.the.East.Sea.Road.1080p.WEB-JOD":      {Fits: true, Maybe: true, Known: true},
		"Show.S02E07.For.the.Title.of.Strongest.480p.WEB-JOD": {Fits: true, Moved: true, Maybe: true, Known: true},
		"Show.S02E03.Something.Entirely.Else.1080p.WEB-JOD":   {Maybe: true},
		"Show.S02E04.Something.Entirely.Else.1080p.WEB-JOD":   {Maybe: true},
		"Show.S02E05.Something.Entirely.Else.1080p.WEB-JOD":   {Maybe: true},
		"Show.S02E07.Something.Entirely.Else.1080p.WEB-JOD":   {Known: true},
		"Show.S05E01.Something.Entirely.Else.1080p.WEB-JOD":   {},
	} {
		got, ok := EpisodeNamed(releasename.Parse(name, releasename.Hints{Show: true}), eps)
		got.Episode = EpisodeRef{}
		if !ok || got != want {
			t.Errorf("%s: %+v %v, want %+v", name, got, ok, want)
		}
	}
	for _, name := range []string{"Show.S02E02.Pilot.1080p.WEB-JOD", "Show.S02E02.1080p.WEB-JOD", "Show.S02.1080p.WEB-JOD"} {
		if got, ok := EpisodeNamed(releasename.Parse(name, releasename.Hints{Show: true}), eps); ok {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// A file whose name has other words between the season's name and its number
// is not read by that number, which would be the show's own.
func TestWordsAfterTypedName3078(t *testing.T) {
	_, eps := arcs()
	for _, rest := range []string{"Final - 05", "Extra Part 2", "- Act 2"} {
		name := "[Desu] Super Dragon Ball Heroes Big Bang Mission " + rest + " [1080p].mkv"
		if found, _ := MatchEpisodes(ParseForShow(name, releasename.Hints{}, heroes(), nil, OrderAired, eps, NumberingUnsure), OrderAired, eps); len(found) > 0 {
			t.Errorf("%s: read as %s", rest, labels(found))
		}
	}
}
