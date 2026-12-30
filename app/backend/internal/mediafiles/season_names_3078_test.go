package mediafiles

import (
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

func season(n int, name string, other ...string) Part {
	return Part{Kind: "season", Number: &n, Name: name, OtherNames: seasonWords(other...)}
}

func seasonWords(names ...string) (out []SeasonWord) {
	for _, n := range names {
		out = append(out, SeasonWord{Name: n})
	}
	return out
}

func symphonia(words ...string) TitleRef {
	t := TitleRef{ID: 1, Name: "Tales of Symphonia: The Animation", Aliases: []string{"Tales of Symphonia"}, Kind: "show"}
	t.NameSeasons([]Part{season(1, "Season 1"), season(2, "Tales of Symphonia The Animation: Tethe'alla"), season(3, "Tales of Symphonia The Animation: United Worlds", words...)})
	return t
}

// symphoniaArc has the arc's name as a search word of the show and as a name of season 2.
func symphoniaArc() TitleRef {
	t := symphonia()
	t.Aliases = append(t.Aliases, "Tales of Symphonia Tethe'alla Arc")
	t.SeasonWords = map[int][]SeasonWord{2: seasonWords("Tethe'alla Arc")}
	return t
}

func heroes() TitleRef {
	t := TitleRef{ID: 2, Name: "Super Dragon Ball Heroes", Aliases: []string{"Super Dragon Ball Heroes Universe Mission"}, Kind: "show"}
	t.NameSeasons([]Part{season(2, "Universe Mission"), season(3, "Universe Creation Arc", "Big Bang Mission"), season(4, "Conflict Arc"), season(5, "Supreme Kai of Time Arc", "Ultra God Mission")})
	return t
}

func TestSeasonNames3078(t *testing.T) {
	for name, want := range map[string]struct {
		show     TitleRef
		kind     string
		season   int
		episodes []int
	}{
		"[Final8]Tales of Symphonia - Tethe`alla - 02 (DVD 10-bit 1024x576 x264 AAC)[C5F781FF]":                       {symphonia(), releasename.KindEpisode, 2, []int{2}},
		"[Final8]Tales of Symphonia - United World - 02 (DVD 10-bit 848x480 x264 AAC)[3E8F969D]":                      {symphonia("United World"), releasename.KindEpisode, 3, []int{2}},
		"[Final8]Tales of Symphonia United World - 3rd Season 01-03 (BD 10-bit 1280x720 x264 AAC)":                    {symphonia("United World"), releasename.KindMultiEpisode, 3, []int{1, 2, 3}},
		"[Desu is dead] Super Dragon Ball Heroes Big Bang Mission Episode 5 (SDBH Episode 25) [1080p]":                {heroes(), releasename.KindEpisode, 3, []int{5}},
		"[Desu is dead] Super Dragon Ball Heroes Ultra God Mission Episode 4 (SDBH EP44) [1080p]":                     {heroes(), releasename.KindEpisode, 5, []int{4}},
		"Super Dragon Ball Heroes Universe Mission - 09 [1080p]":                                                      {heroes(), releasename.KindAbsolute, 0, []int{9}},
		"Super.Dragon.Ball.Heroes.Universe.Mission-9.[1080p]":                                                         {heroes(), releasename.KindAbsolute, 0, []int{9}},
		"[Desu] Super Dragon Ball Heroes - Big Bang Mission-9 [1080p]":                                                {heroes(), releasename.KindEpisode, 3, []int{9}},
		"[Desu] Super Dragon Ball Heroes Universe Mission-09v2 [1080p]":                                               {heroes(), releasename.KindAbsolute, 0, []int{9}},
		"[Desu] Super Dragon Ball Heroes Universe Mission-01~06 [1080p]":                                              {heroes(), releasename.KindMultiEpisode, 2, []int{1, 2, 3, 4, 5, 6}},
		"[Desu] Super Dragon Ball Heroes - Conflict Arc (1080p)":                                                      {heroes(), releasename.KindSeasonPack, 4, nil},
		"[Desu] Super Dragon Ball Heroes - Conflict Arc (Episodes 1-13) (1080p)":                                      {heroes(), releasename.KindMultiEpisode, 4, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}},
		`[1/8] "[Tsundere] Tales of Symphonia ~ Tethe'alla Arc - 02 [BDRip h264 1920x1080 10bit FLAC][D76334CE].mkv"`: {symphoniaArc(), releasename.KindEpisode, 2, []int{2}},
		"[Tsundere] Tales of Symphonia ~ Tethealla Arc - 01v2 [BDRip h264 1920x1080 10bit FLAC][57648F61]":            {symphoniaArc(), releasename.KindEpisode, 2, []int{1}},
		"Tales.of.Symphonia.Tethealla.02.1080p.BluRay.x264-GRP":                                                       {symphoniaArc(), releasename.KindEpisode, 2, []int{2}},
	} {
		lib := []TitleRef{want.show}
		p := ParseForLibrary(name, releasename.Hints{Show: true}, lib)
		m := MatchTitle(p, lib)
		if m.Title == nil || p.Show == nil {
			t.Errorf("%s: no match: %s", name, m.Detail)
			continue
		}
		got := 0
		if len(p.Show.Seasons) > 0 {
			got = p.Show.Seasons[0]
		}
		if p.Kind.Value != want.kind || got != want.season || !slices.Equal(slices.Concat(p.Show.Episodes, p.Show.Absolute), want.episodes) {
			t.Errorf("%s: %s season %d %+v, want %+v", name, p.Kind.Value, got, *p.Show, want)
		}
	}
	for name, show := range map[string]TitleRef{
		"[Desu] Super Dragon Ball Heroes - Big Bang Mission Part 1 (Episodes 1-6) (1080p)":         heroes(),
		"[Final8]Tales of Symphonia United World - 3rd Season (Episodes 2-3) [1080p]":              symphonia("United World"),
		"Super.Dragon.Ball.Heroes.Universe.Mission-9.5.[1080p]":                                    heroes(),
		"[Desu] Super Dragon Ball Heroes - Conflict Arc Part 1 (Episodes 7-12) (1080p)":            heroes(),
		"[Final8]Tales of Symphonia United World - 2nd Season 01-03 (BD 10-bit 1280x720 x264 AAC)": symphonia("United World"),
	} {
		lib := []TitleRef{show}
		if p := ParseForLibrary(name, releasename.Hints{Show: true}, lib); MatchTitle(p, lib).Title != nil {
			t.Errorf("%s: read as %+v", name, p.Show)
		}
	}
}

// A file named with a glued running number is that number at import too.
func TestGluedRunningNumberFile3078(t *testing.T) {
	var eps []EpisodeRef
	for i := 1; i <= 19; i++ {
		e := EpisodeRef{ItemID: int64(i), Season: 1, Episode: i, Absolute: i}
		if i > 6 {
			e.Season, e.Episode = 2, i-6
		}
		eps = append(eps, e)
	}
	p := ParseForShow("Super.Dragon.Ball.Heroes.Universe.Mission-9.[1080p].mkv", releasename.Hints{}, heroes(), nil, OrderAired, eps, NumberingUnsure)
	found, why := MatchEpisodes(p, OrderAired, eps)
	if len(found) != 1 || found[0].Label() != "S02E03" {
		t.Errorf("found %v (%s), want S02E03", found, why)
	}
}

func TestOwnSeasonName(t *testing.T) {
	show := []string{"Dragon Ball", "Fate", "The Long Show: Extra"}
	for in, want := range map[string]string{
		"Dragon Ball Z": "Dragon Ball Z", "Dragon Ball: II": "Dragon Ball: II", "Dragon Ball Season 2": "Dragon Ball Season 2", "Dragon Ball": "Dragon Ball",
		"Long Show Extra: Rising Sun": "Rising Sun", "Dragon Balls Rising": "Dragon Balls Rising", "Rising": "Rising", "": "", "Fate's Rising": "Fate's Rising",
	} {
		if got := OwnSeasonName(in, show); got != want {
			t.Errorf("OwnSeasonName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanSeasonWords(t *testing.T) {
	show := TitleRef{Name: "Super Dragon Ball Heroes", Aliases: []string{"SDBH"}, Kind: "show"}
	parts := []Part{season(1, "Prison Planet Arc"), season(2, "Conflict Arc", "Universe Mission"), season(3, "Creation Arc")}
	if got, ok := CleanSeasonWords(seasonWords(" Super Dragon Ball Heroes  Big Bang Mission ", "big bang mission", ""), 3, show, parts); !ok || !slices.Equal(got, seasonWords("Big Bang Mission")) {
		t.Errorf("got %v, %v", got, ok)
	}
	if got, ok := CleanSeasonWords(seasonWords("Universe Mission"), 2, show, parts); !ok || len(got) != 1 {
		t.Errorf("a season's own name again: %v, %v", got, ok)
	}
	if got, ok := CleanSeasonWords(nil, 2, show, parts); !ok || len(got) != 0 {
		t.Errorf("clearing: %v, %v", got, ok)
	}
	for _, bad := range []string{"universe mission", "Prison Planet Arc", "Season 4", "Specials", "2024", "Super Dragon Ball Heroes", "SDBH", "one two three four five six seven"} {
		if got, ok := CleanSeasonWords(seasonWords(bad), 3, show, parts); ok {
			t.Errorf("%q was taken as %v", bad, got)
		}
	}
	if _, ok := CleanSeasonWords(seasonWords("Mission"), 0, show, parts); ok {
		t.Error("the specials took a name")
	}
	// The same name on a later season is fine when it starts at a later number.
	for _, c := range []struct {
		season, first int
		ok            bool
	}{{3, 7, true}, {1, 7, false}, {3, 1, false}, {3, 0, false}, {3, -2, false}, {3, 1000, false}} {
		if got, ok := CleanSeasonWords([]SeasonWord{{"Universe Mission", c.first}}, c.season, show, parts); ok != c.ok {
			t.Errorf("season %d from %d: %v %v", c.season, c.first, got, ok)
		}
	}
	// The details source's own name for the later season gives way to what the
	// person said of it.
	own := []Part{season(1, "Season 1"), season(2, "Universe Mission")}
	if _, ok := CleanSeasonWords(seasonWords("Universe Mission"), 1, show, own); ok {
		t.Error("two seasons were given one name from 1")
	}
	own[1].OtherNames = []SeasonWord{{"Universe Mission", 7}}
	if _, ok := CleanSeasonWords(seasonWords("Universe Mission"), 1, show, own); !ok {
		t.Error("the first season of the arc was refused")
	}
	if _, ok := CleanSeasonWords(seasonWords("one", "two", "three", "four"), 3, show, parts); ok {
		t.Error("four names were taken")
	}
	if got, ok := CleanSeasonWords([]SeasonWord{{"Hero's Bang", 0}, {"Heros Bang", 12}}, 3, show, parts); ok {
		t.Errorf("one name from two numbers: %v", got)
	}
}

func TestByFirstHalfOfName3078(t *testing.T) {
	eps := []EpisodeRef{
		{ItemID: 5, Season: 2, Episode: 5, Name: "Change Tears to Courage: Kaoru Kamiya's Choice"},
		{ItemID: 6, Season: 2, Episode: 6, Name: "For the Title of Strongest: Aoshi's New Conflict"},
		{ItemID: 7, Season: 2, Episode: 7, Name: "The Girl Bandit: Misao Makimachi's Hidden Side"},
		{ItemID: 8, Season: 2, Episode: 8, Name: "Conquered Village: The Grasp of Shishio's Hands"},
		{ItemID: 9, Season: 2, Episode: 9, Name: "The Long Reunion: Part 1"},
		{ItemID: 10, Season: 2, Episode: 10, Name: "The Long Reunion: Part 2"},
		{ItemID: 11, Season: 2, Episode: 11, Name: "Finale: The Last Stand"},
		{ItemID: 12, Season: 2, Episode: 12, Name: "The Last Stand: After"},
		{ItemID: 14, Season: 2, Episode: 14, Name: "The Grand Finale: Performances"},
		{ItemID: 15, Season: 2, Episode: 15, Name: "Grand Finale: Results"},
		{ItemID: 13, Season: 3, Episode: 1, Name: "Another Season Name: Begins"},
	}
	for name, want := range map[string]string{
		"Rurouni.Kenshin.s02e05.For.the.Title.of.Strongest.DVDRip.480p.x264.AC3.DL-BoB": "S02E06",
		"Rurouni.Kenshin.s02e06.The.Girl.Bandit.DVDRip.480p.x264-BoB":                   "S02E07",
		"Rurouni.Kenshin.s02e07.Conquered.Village.DVDRip.480p.x264-BoB":                 "S02E08",
		"Rurouni.Kenshin.s02e08.Conquered.Village.DVDRip.480p.x264-BoB":                 "S02E08",
		"Rurouni.Kenshin.s02e05.The.Long.Reunion.DVDRip.480p.x264-BoB":                  "S02E05", // two episodes start so
		"Rurouni.Kenshin.s02e11.The.Last.Stand.DVDRip.480p.x264-BoB":                    "S02E11", // the numbered one says it too
		"Rurouni.Kenshin.s02e15.The.Grand.Finale.DVDRip.480p.x264-BoB":                  "S02E15",
		"Rurouni.Kenshin.s02e05.Another.Season.Name.DVDRip.480p.x264-BoB":               "S02E05",
		"Rurouni.Kenshin.s02e05.Finale.DVDRip.480p.x264-BoB":                            "S02E05", // too short to tell
		"Rurouni.Kenshin.s02e05.DVDRip.480p.x264-BoB":                                   "S02E05",
	} {
		found, why := MatchEpisodes(releasename.Parse(name, releasename.Hints{Show: true}), OrderAired, eps)
		if len(found) != 1 || found[0].Label() != want {
			t.Errorf("%s: %v %s, want %s", name, found, why, want)
		}
	}
}

func TestCouldBeShow(t *testing.T) {
	old := TitleRef{ID: 1, Name: "Rurouni Kenshin", Year: 1996, Kind: "show"}
	remake := TitleRef{ID: 2, Name: "Rurouni Kenshin", Year: 2023, Kind: "show"}
	marked := TitleRef{ID: 2, Name: "Rurouni Kenshin (2023)", Year: 2023, Kind: "show"}
	brother := TitleRef{ID: 5, Name: "Rurouni Kenshin: Brotherhood", Aliases: []string{"Rurouni Kenshin (2009)", "Rurouni Kenshin"}, Year: 2009, Kind: "show"}
	noYear := TitleRef{ID: 6, Name: "Rurouni Kenshin", Kind: "show"}
	uk, us := TitleRef{ID: 3, Name: "The Office", Year: 2001, Kind: "show"}, TitleRef{ID: 4, Name: "The Office (US)", Year: 2005, Kind: "show"}
	innocent, theInnocent := TitleRef{ID: 7, Name: "Innocent", Year: 2018, Kind: "show"}, TitleRef{ID: 8, Name: "The Innocent", Year: 2021, Kind: "show"}
	alsoInnocent := TitleRef{ID: 9, Name: "The Innocent", Aliases: []string{"Innocent (2021)", "Innocent"}, Year: 2021, Kind: "show"}
	at := func(y int) time.Time { return time.Date(y, 6, 1, 0, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		name     string
		t, other TitleRef
		posted   time.Time
		want     bool
	}{
		{"Rurouni.Kenshin.S02E02.1080p.WEB-JOD", old, remake, at(2024), true},
		{"Rurouni.Kenshin.S02E02.1080p.WEB-JOD", old, marked, at(2024), true},
		{"Rurouni.Kenshin.S02E02.1080p.WEB-JOD", marked, old, at(2024), true},
		{"Rurouni.Kenshin.S02E02.1080p.WEB-JOD", old, remake, time.Time{}, true},
		{"Rurouni.Kenshin.S02E02.1080p.WEB-JOD", old, remake, at(2012), false},
		{"Rurouni.Kenshin.1996.S02E02.1080p.WEB-JOD", old, remake, at(2024), false},
		{"Rurouni.Kenshin.S02E02.1080p.WEB-JOD", old, brother, at(2024), false}, // only among its other names
		{"Rurouni.Kenshin.S02E02.1080p.WEB-JOD", brother, old, at(2024), true},
		{"Rurouni.Kenshin.2015.S02E02.1080p.WEB-JOD", noYear, old, at(2024), false},
		{"The.Office.S01E01.1080p.WEB-GRP", uk, us, at(2024), false},
		{"The.Office.S01E01.1080p.WEB-GRP", us, uk, at(2024), true},
		{"The.Office.US.S01E01.1080p.WEB-GRP", us, uk, at(2024), false},
		{"Rurouni.Kenshin.S02E02.1080p.WEB-JOD", old, uk, at(2024), false},
		{"Innocent.S01.1080p.WEB-GRP", innocent, theInnocent, at(2024), false},
		{"The Innocent S01 WEB-DL 1080p NF Rus Eng", innocent, theInnocent, at(2024), true},
		{"Innocent.S01.1080p.WEB-GRP", theInnocent, innocent, at(2024), true},
		{"The.Innocent.S01.1080p.WEB-GRP", theInnocent, innocent, at(2024), false},
		{"Innocent.S01.1080p.WEB-GRP", innocent, alsoInnocent, at(2024), true},
	} {
		if got := CouldBeShow(releasename.Parse(c.name, releasename.Hints{Show: true}), c.t, c.other, c.posted); got != c.want {
			t.Errorf("%s for %s (%d), other %s (%d), posted %d: %v", c.name, c.t.Name, c.t.Year, c.other.Name, c.other.Year, c.posted.Year(), got)
		}
	}
}

// A season given by its name is the show's own season, also when releases
// number that season's episodes another way.
func TestSeasonByNameUsesOwnNumbers3078(t *testing.T) {
	var eps []EpisodeRef
	for i := 1; i <= 24; i++ {
		e := EpisodeRef{ItemID: int64(i), Season: 1, Episode: i}
		if i > 12 {
			e.AltSeason, e.AltEpisode = 2, i-12
		}
		eps = append(eps, e)
	}
	for i := 1; i <= 12; i++ {
		eps = append(eps, EpisodeRef{ItemID: int64(100 + i), Season: 2, Episode: i, AltSeason: 3, AltEpisode: i})
	}
	lib := []TitleRef{{ID: 1, Name: "Some Show", Kind: "show"}}
	lib[0].NameSeasons([]Part{season(2, "Season 2", "Big Bang Mission")})
	for name, want := range map[string]int64{"Some Show Big Bang Mission 05 [1080p]": 105, "Some Show S02E05 [1080p]": 17} {
		found, why := MatchEpisodes(ParseForLibrary(name, releasename.Hints{Show: true}, lib), OrderAired, eps)
		if len(found) != 1 || found[0].ItemID != want {
			t.Errorf("%s: %v %s, want item %d", name, found, why, want)
		}
	}
}

// A file with a glued number counts as its spaced spelling does.
func TestGluedNumberCountsLikeSpaced3078(t *testing.T) {
	show := TitleRef{ID: 1, Name: "Some Show", Aliases: []string{"Some Show Rising"}, Kind: "show", SeasonNames: map[int]string{2: "Rising"}}
	var eps []EpisodeRef
	for i := 1; i <= 24; i++ {
		e := EpisodeRef{ItemID: int64(i), Season: 1, Episode: i, Absolute: i}
		if i > 12 {
			e.Season, e.Episode = 2, i-12
		}
		eps = append(eps, e)
	}
	for _, by := range []Numbering{NumberingUnsure, NumberingBySeason, NumberingByRunning} {
		var got [2]string
		for i, name := range []string{"[Grp] Some Show Rising-03 [1080p].mkv", "[Grp] Some Show Rising - 03 [1080p].mkv"} {
			found, _ := MatchEpisodes(ParseForShow(name, releasename.Hints{}, show, nil, OrderAired, eps, by), OrderAired, eps)
			if len(found) == 1 {
				got[i] = found[0].Label()
			}
		}
		if got[0] != got[1] || got[0] == "" {
			t.Errorf("numbering %d: glued %q, spaced %q", by, got[0], got[1])
		}
	}
}
