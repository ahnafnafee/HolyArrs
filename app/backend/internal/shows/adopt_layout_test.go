package shows

import (
	"fmt"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// cours is a TheTVDB anime in two seasons of twelve whose running numbers
// count every episode, with no gap. split makes TheTVDB keep the double
// first episode as two (S01E01 and S01E02), and recap adds a recap it
// lists as a regular S01E13: a fansub group counts the double episode as
// one and skips the recap, so from there its running numbers are one
// behind TheTVDB's.
func cours(split, recap bool) metadata.Show {
	sh := metadata.Show{Source: "tvdb", Name: "Show", Year: 2024}
	abs := 0
	add := func(season, n int, name string) {
		abs++
		sh.Episodes = append(sh.Episodes, metadata.Episode{Season: season, Number: n, Absolute: abs, Name: name})
	}
	first := 1
	if split {
		add(1, 1, "Opening (1)")
		add(1, 2, "Opening (2)")
		first = 3
	}
	for n := first; n <= 12; n++ {
		add(1, n, fmt.Sprintf("Story %02d", n))
	}
	if recap {
		add(1, 13, "Recap")
	}
	for n := 1; n <= 12; n++ {
		add(2, n, fmt.Sprintf("Second %02d", n))
	}
	return sh
}

// onePieceStandIns is the TMDB layout of One Piece with stand-in names
// where the real ones are not known yet. burning keeps S16E14's name.
func onePieceStandIns(burning bool) metadata.Show {
	sh := onePiece("tmdb")
	for i := range sh.Episodes {
		if e := sh.Episodes[i]; e.Season == 16 && e.Number >= 12 && (e.Number != 14 || !burning) {
			sh.Episodes[i].Name = fmt.Sprintf("Episode %d", e.Number)
		}
	}
	return sh
}

// namesLab is a TMDB show with names that start alike, names in parts and
// names spelt a little apart from TheTVDB's.
func namesLab() metadata.Show {
	sh := metadata.Show{Source: "tmdb", Name: "Lab Show", Year: 2025}
	for _, e := range []struct {
		s, n int
		name string
	}{
		{5, 1, "The Midnight Express Returns"}, {5, 2, "The Midnight Express Departs"}, {5, 3, "Short Tale"},
		{6, 1, "Into the Storm (1)"}, {6, 2, "Into the Storm (2)"},
		{7, 1, "The Color of Magic"}, {7, 2, "Midnight Train"}, {7, 3, "Midnight Trail"}, {7, 4, "Story Four"},
	} {
		sh.Episodes = append(sh.Episodes, metadata.Episode{Season: e.s, Number: e.n, Name: e.name})
	}
	return sh
}

// TestMapEpisodeFilesLayouts is the table of layouts where numbers alone
// would put a file on the wrong episode: a file is left alone with a
// reason, never linked wrongly.
func TestMapEpisodeFilesLayouts(t *testing.T) {
	cases := []struct {
		name  string
		show  metadata.Show
		order string
		want  map[string]fileWant
	}{
		// Running numbers alone link nothing outside a move, in these
		// layouts or any other.
		// A name with no episode name here to check it by.
		{"stand-in names on TMDB place no titled file by number", onePieceStandIns(false), "aired", map[string]fileWant{
			"Show - S16E13 - 592 - Burning Island [HDTV-1080p].mkv": {why: "gives that episode no name to check it by"}}},
		{"stand-in names on TMDB: the name alone may place it", onePieceStandIns(true), "aired", map[string]fileWant{
			"Show - S16E13 - 592 - Burning Island [HDTV-1080p].mkv": {eps: []string{"S16E14"}, check: checkByName}}},
		{"stand-in names on TMDB place no titled daily file by its day", func() metadata.Show {
			sh := dailyLab()
			sh.Episodes[1].Name = "Episode 2"
			return sh
		}(), "daily", map[string]fileWant{
			"Daily Lab - 2024-01-05 - Guest Night [WEBDL-1080p].mkv": {why: "gives that day's episode no name to check it by"}}},
		// Names like no episode's on TheTVDB keep their numbers, and a
		// season of them is no other layout (another language, edited titles).
		{"names like no episode's do not outvote a season on TheTVDB", labSeasons("tvdb"), "aired", map[string]fileWant{
			"Lab Show - S03E07 - Old Name A [HDTV-720p].mkv": {eps: []string{"S03E07"}, check: checkNumber},
			"Lab Show - S03E08 - Old Name B [HDTV-720p].mkv": {eps: []string{"S03E08"}, check: checkNumber},
			"Lab Show - S03E09 - Story 09 [HDTV-720p].mkv":   {eps: []string{"S03E09"}, check: checkAgree},
			"Lab.Show.S03E10.1080p.WEB-DL-GRP.mkv":           {eps: []string{"S03E10"}, check: checkNumber}}},
		// Names cut short.
		{"a cut-short name must start one episode's name only", namesLab(), "aired", map[string]fileWant{
			"Lab Show - S05E01 - The Midnight Express... [HDTV-720p].mkv":     {check: checkDisagree, why: "which no episode here is called"},
			"Lab Show - S05E02 - The Midnight Express Dep... [HDTV-720p].mkv": {eps: []string{"S05E02"}, check: checkAgree},
			"Lab Show - S05E03 - Short T... [HDTV-720p].mkv":                  {check: checkDisagree, why: "which no episode here is called"}}},
		// Part numbers written several ways.
		// Stand-ins in a file name are names.
		// A running number beside the numbers, with no name.
		{"a running number that is another episode's", fmab("tvdb", true), "aired", map[string]fileWant{
			"Fullmetal Alchemist Brotherhood - S01E21 - 024 - Bluray-1080p.mkv": {check: checkDisagree, why: "running number 24 says S01E23"}}},
		{"a running number that is no episode's keeps TheTVDB's numbers", fmab("tvdb", true), "aired", map[string]fileWant{
			"Fullmetal Alchemist Brotherhood - S01E21 - 021 - Bluray-1080p.mkv":                 {eps: []string{"S01E21"}, check: checkDisagree},
			"Fullmetal Alchemist Brotherhood - S01E22 - 023 - Distant Backs [Bluray-1080p].mkv": {eps: []string{"S01E22"}, check: checkAgree}}},
		// Close names confirm, never move.
		{"a close name confirms its numbers' episode", namesLab(), "aired", map[string]fileWant{
			"Lab Show - S07E01 - The Colour of Magic [HDTV-720p].mkv": {eps: []string{"S07E01"}, check: checkAgree},
			"Lab Show - S07E02 - Midnight Trains [HDTV-720p].mkv":     {eps: []string{"S07E02"}, check: checkAgree}}},
		{"a name as close to another episode confirms nothing", namesLab(), "aired", map[string]fileWant{
			"Lab Show - S07E02 - Midnight Trai [HDTV-720p].mkv": {check: checkDisagree, why: "which no episode here is called"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { checkMapped(t, c.show, c.order, c.want) })
	}
}
