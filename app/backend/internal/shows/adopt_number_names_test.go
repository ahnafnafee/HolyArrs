package shows

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// numberNamed is a TMDB show whose season holds the given episode names,
// keyed by episode number.
func numberNamed(season int, names map[int]string) metadata.Show {
	sh := metadata.Show{Source: "tmdb", Name: "Lab Show", Year: 2025}
	for n := 1; n <= 30; n++ {
		if name, ok := names[n]; ok {
			sh.Episodes = append(sh.Episodes, metadata.Episode{Season: season, Number: n, Name: name})
		}
	}
	return sh
}

// Episode names that are a number, "Episode N", or a part number written
// another way (#2967): the numbers match and so do the names.
func TestMapEpisodeFilesNumberNames(t *testing.T) {
	one := func(season, n int, name, file string) (metadata.Show, map[string]fileWant, string) {
		code := "S0" + string(rune('0'+season%10))
		if season > 9 {
			code = "S" + string(rune('0'+season/10)) + string(rune('0'+season%10))
		}
		code += "E" + string(rune('0'+n/10)) + string(rune('0'+n%10))
		return numberNamed(season, map[int]string{n: name}),
			map[string]fileWant{"Lab Show - " + code + " - " + file + " WEBDL-1080p.mkv": {eps: []string{code}}}, code
	}
	for _, c := range []struct {
		s, n         int
		source, file string
	}{
		{1, 1, "Episode 1", "Episode 1"},    // Fleabag
		{1, 14, "Episode 14", "Episode 14"}, // Blossoms Shanghai
		{7, 8, "100", "100"},                // Suits
		{1, 10, "1984", "1984"},             // Halt and Catch Fire
		{4, 8, "48:1", "48-1"},              // The Crown
		{2, 3, "TBA", "TBA"},
	} {
		sh, want, code := one(c.s, c.n, c.source, c.file)
		for k, w := range want {
			w.check = checkNumber
			want[k] = w
		}
		t.Run(code+" "+c.file, func(t *testing.T) { checkMapped(t, sh, "aired", want) })
	}
	t.Run("two stand-ins in one file", func(t *testing.T) {
		checkMapped(t, numberNamed(1, map[int]string{1: "Episode 1", 2: "Episode 2"}), "aired", map[string]fileWant{
			"Lab Show - S01E01-E02 - Episode 1 + Episode 2 WEBDL-1080p.mkv": {eps: []string{"S01E01", "S01E02"}, check: checkNumber}})
	})
	t.Run("a stand-in that is not the file's name places nothing", func(t *testing.T) {
		checkMapped(t, numberNamed(1, map[int]string{2: "Episode 2", 3: "Episode 3"}), "aired", map[string]fileWant{
			"Lab Show - S01E03 - Episode 2 WEBDL-1080p.mkv": {why: "gives that episode no name to check it by"}})
	})
	t.Run("a special is still not placed by its numbers", func(t *testing.T) {
		checkMapped(t, numberNamed(0, map[int]string{3: "Episode 3"}), "aired", map[string]fileWant{
			"Lab Show - S00E03 - Episode 3 WEBDL-1080p.mkv": {why: "S00E03 is a special"}})
	})
	for _, c := range []struct {
		name string
		s, n int
		eps  map[int]string
		file string
	}{
		{"part written in words and Roman numerals", 11, 11, map[int]string{10: "Imaginationland", 11: "Imaginationland, Episode II", 12: "Imaginationland, Episode III"}, "Imaginationland (2)"},
		{"Roman numeral before the part number", 6, 5, map[int]string{4: "Dreamland (1)", 5: "Dreamland II (2)"}, "Dreamland (2)"},
		{"a name that ends in dots", 6, 11, map[int]string{11: "If...", 12: "If There's Anything I Can't Stand"}, "If…"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, want, _ := one(c.s, c.n, "", c.file)
			for k, w := range want {
				w.check = checkAgree
				want[k] = w
			}
			checkMapped(t, numberNamed(c.s, c.eps), "aired", want)
		})
	}
}

// What the number-name rules (#2967) still leave alone, or move by name.
func TestMapEpisodeFilesNumberNamesStrict(t *testing.T) {
	xfiles := numberNamed(6, map[int]string{4: "Dreamland (1)", 5: "Dreamland II (2)", 6: "Triangle"})
	for _, c := range []struct {
		name string
		show metadata.Show
		want map[string]fileWant
	}{
		{"the other part number goes to the other part", xfiles, map[string]fileWant{
			"Lab Show - S06E05 - Dreamland (1) WEBDL-1080p.mkv": {eps: []string{"S06E04"}, check: checkByName}}},
		{"a part the show lacks", xfiles, map[string]fileWant{
			"Lab Show - S06E05 - Dreamland (3) WEBDL-1080p.mkv": {check: checkDisagree, why: "which no episode here is called"}}},
		{"a part of another story", xfiles, map[string]fileWant{
			"Lab Show - S06E05 - Triangle (2) WEBDL-1080p.mkv": {check: checkDisagree, why: "which no episode here is called"}}},
		{"a cut name that is only the start of the name", numberNamed(6, map[int]string{11: "Iffy...", 12: "If Only"}), map[string]fileWant{
			"Lab Show - S06E11 - If… WEBDL-1080p.mkv": {check: checkDisagree, why: "which no episode here is called"}}},
		{"a number name that is another episode's number", numberNamed(7, map[int]string{8: "100", 9: "101"}), map[string]fileWant{
			"Lab Show - S07E08 - 101 WEBDL-1080p.mkv": {why: "gives that episode no name to check it by"}}},
		{"a real name over a stand-in", numberNamed(1, map[int]string{2: "Episode 2"}), map[string]fileWant{
			"Lab Show - S01E02 - The Real Name WEBDL-1080p.mkv": {why: "gives that episode no name to check it by"}}},
		{"a stand-in with another number than the episode's", numberNamed(1, map[int]string{3: "TBA"}), map[string]fileWant{
			"Lab Show - S01E03 - Episode 4 WEBDL-1080p.mkv": {why: "gives that episode no name to check it by"}}},
		{"one real name beside a stand-in in a double episode", numberNamed(1, map[int]string{1: "Episode 1", 2: "Episode 2"}), map[string]fileWant{
			"Lab Show - S01E01-E02 - Episode 1 + The Real Name WEBDL-1080p.mkv": {why: "gives that episode no name to check it by"}}},
		{"another file of the season says its numbers are off", numberNamed(1, map[int]string{1: "Episode 1", 2: "Harbour Lights", 3: "Winter Garden"}), map[string]fileWant{
			"Lab Show - S01E01 - Episode 1 WEBDL-1080p.mkv":     {why: whyNumbersAlone},
			"Lab Show - S01E02 - Winter Garden WEBDL-1080p.mkv": {eps: []string{"S01E03"}, check: checkByName}}},
	} {
		t.Run(c.name, func(t *testing.T) { checkMapped(t, c.show, "aired", c.want) })
	}
}

// A file saved while the episode had no name yet carries another stand-in
// than the source gives now.
func TestMapEpisodeFilesOtherStandIn(t *testing.T) {
	for source, files := range map[string][]string{
		"Episode 3": {"TBA", "TBD", "Folge 3", "3"},
		"TBA":       {"Episode 3", "TBD"},
	} {
		for _, file := range files {
			t.Run(file+" for "+source, func(t *testing.T) {
				checkMapped(t, numberNamed(2, map[int]string{3: source}), "aired", map[string]fileWant{
					"Lab Show - S02E03 - " + file + " WEBDL-1080p.mkv": {eps: []string{"S02E03"}, check: checkNumber}})
			})
		}
	}
	t.Run("a daily show", func(t *testing.T) {
		sh := dailyLab()
		sh.Episodes[1].Name = "Episode 2"
		checkMapped(t, sh, "daily", map[string]fileWant{
			"Daily Lab - 2024-01-05 - TBA [WEBDL-1080p].mkv": {eps: []string{"S29E02"}, check: checkNumber}})
	})
}

// Names that end in a numeral of their own keep agreeing with the part
// they are, and a season split by the release names its own numbers.
func TestMapEpisodeFilesOwnNumeral(t *testing.T) {
	checkMapped(t, numberNamed(6, map[int]string{4: "Dreamland (1)", 5: "Dreamland II (2)"}), "aired", map[string]fileWant{
		"Lab Show - S06E05 - Dreamland II WEBDL-1080p.mkv": {eps: []string{"S06E05"}, check: checkAgree}})
	checkMapped(t, numberNamed(1, map[int]string{5: "You and I (1)", 6: "You and I (2)"}), "aired", map[string]fileWant{
		"Lab Show - S01E05 - You and I WEBDL-1080p.mkv": {eps: []string{"S01E05"}, check: checkAgree}})
	split := numberNamed(1, map[int]string{13: "Episode 13"})
	split.Episodes[0].AltSeason, split.Episodes[0].AltEpisode = 2, 1
	checkMapped(t, split, "aired", map[string]fileWant{
		"Lab Show - S02E01 - Episode 1 WEBDL-1080p.mkv": {eps: []string{"S01E13"}, check: checkNumber}})
}

// A season the source splits otherwise than Sonarr did: the file's numbers
// are one episode's by release name and another's here, and "TBA" does not
// tell which.
func TestMapEpisodeFilesStandInTwoWays(t *testing.T) {
	sh := metadata.Show{Source: "tmdb", Name: "Lab Show", Year: 2025, Episodes: []metadata.Episode{
		{Season: 1, Number: 13, Name: "Harbour Lights", AltSeason: 2, AltEpisode: 1},
		{Season: 2, Number: 1, Name: "TBA", AltSeason: 3, AltEpisode: 1}}}
	checkMapped(t, sh, "aired", map[string]fileWant{"Lab Show - S02E01 - TBA WEBDL-1080p.mkv": {why: "gives that episode no name to check it by"}})
	sh.Episodes[0].Name = "Episode 13"
	checkMapped(t, sh, "aired", map[string]fileWant{"Lab Show - S02E01 - TBA WEBDL-1080p.mkv": {why: "gives that episode no name to check it by"}})
}

// A two-part story and its two-part sequel: the closer name is the episode.
func TestMapEpisodeFilesSequelInParts(t *testing.T) {
	sh := numberNamed(4, map[int]string{2: "Quarry (1)", 3: "Quarry (2)", 4: "Quarry II (1)", 5: "Quarry II (2)"})
	for file, want := range map[string]fileWant{
		"Lab Show - S04E03 - Quarry (2) WEBDL-1080p.mkv":    {eps: []string{"S04E03"}, check: checkAgree},
		"Lab Show - S04E05 - Quarry II (2) WEBDL-1080p.mkv": {eps: []string{"S04E05"}, check: checkAgree},
		"Lab Show - S04E05 - Quarry (2) WEBDL-1080p.mkv":    {eps: []string{"S04E03"}, check: checkByName},
		"Lab Show - S04E09 - Quarry II (2) WEBDL-1080p.mkv": {eps: []string{"S04E05"}, check: checkByName},
	} {
		checkMapped(t, sh, "aired", map[string]fileWant{file: want})
	}
}
