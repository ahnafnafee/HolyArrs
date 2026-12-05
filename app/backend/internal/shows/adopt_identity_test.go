package shows

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// fmab is Fullmetal Alchemist: Brotherhood as HolyArrs' readers return it.
// TheTVDB counts its four OVAs into the running numbers (21, 39, 56 and
// 68), so its S01E21 is running number 22, but the TheTVDB reader drops
// the specials' own running numbers: the regular episodes' numbers skip
// 21, 39 and 56. TMDB gives no running numbers and lists The Blind
// Alchemist as its second special; blind false leaves it out.
func fmab(source string, blind bool) metadata.Show {
	sh := metadata.Show{Source: source, Name: "Fullmetal Alchemist: Brotherhood", Year: 2009}
	ovas := []string{"The Blind Alchemist", "Simple People", "Tales of the Master", "Yet Another Man's Battlefield"}
	ovaAbs := []int{21, 39, 56, 68}
	if source == "tvdb" {
		for i, n := range ovas {
			sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 0, Number: i + 1, Name: n})
		}
	} else {
		for i, n := range []string{ovas[1], ovas[0], ovas[2], ovas[3]} {
			if n == ovas[0] && !blind {
				continue
			}
			sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 0, Number: i + 1, Name: n})
		}
	}
	names := map[int]string{20: "Father Before the Grave", 21: "Advance of the Fool", 22: "Distant Backs"}
	abs := 0
	for n := 1; n <= 64; n++ {
		abs++
		for slices.Contains(ovaAbs, abs) {
			abs++
		}
		e := metadata.Episode{Season: 1, Number: n, Name: names[n]}
		if e.Name == "" {
			e.Name = fmt.Sprintf("Story %02d", n)
		}
		if source == "tvdb" {
			e.Absolute = abs
		}
		sh.Episodes = append(sh.Episodes, e)
	}
	return sh
}

// onePiece is the part of One Piece around running number 591. TheTVDB
// gives its special S00E39 running number 590, which its reader drops, so
// S16E12 is 591 after a gap. The TMDB layout here lists that special as a
// regular S16E12, so every later episode sits one place on, and gives no
// running numbers.
func onePiece(source string) metadata.Show {
	sh := metadata.Show{Source: source, Name: "One Piece", Year: 1999}
	if source == "tvdb" {
		sh.Episodes = []metadata.Episode{
			{Season: 0, Number: 39, Name: "Straw Hat Theater"},
			{Season: 16, Number: 11, Name: "Rescue the Children", Absolute: 589},
			{Season: 16, Number: 12, Name: "Chopper Enraged", Absolute: 591},
			{Season: 16, Number: 13, Name: "Burning Island", Absolute: 592},
			{Season: 21, Number: 194, Name: "Toward the Moon", Absolute: 1085},
		}
		return sh
	}
	sh.Episodes = []metadata.Episode{
		{Season: 16, Number: 11, Name: "Rescue the Children"},
		{Season: 16, Number: 12, Name: "Straw Hat Theater"},
		{Season: 16, Number: 13, Name: "Chopper Enraged"},
		{Season: 16, Number: 14, Name: "Burning Island"},
		{Season: 21, Number: 195, Name: "Toward the Moon"},
	}
	return sh
}

// cleanAnime is a TheTVDB anime whose running numbers count no special.
func cleanAnime() metadata.Show {
	sh := metadata.Show{Source: "tvdb", Name: "Lab Anime", Year: 2024, Episodes: []metadata.Episode{{Season: 0, Number: 1, Name: "Recap"}}}
	for n := 1; n <= 12; n++ {
		sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 1, Number: n, Absolute: n, Name: fmt.Sprintf("Story %02d", n)})
	}
	return sh
}

// lost is the start of Lost: TheTVDB keeps the pilot as two episodes; a
// merged layout keeps it as one, so every later episode is one number down.
func lost(merged bool) metadata.Show {
	sh := metadata.Show{Source: "tvdb", Name: "Lost", Year: 2004}
	names := []string{"Pilot (1)", "Pilot (2)", "Tabula Rasa", "Walkabout"}
	if merged {
		sh.Source, names = "tmdb", []string{"Pilot", "Tabula Rasa", "Walkabout"}
	}
	for i, n := range names {
		sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 1, Number: i + 1, Name: n})
	}
	return sh
}

// labSeasons is a show with named second and third seasons, on TMDB
// unless source says otherwise.
func labSeasons(source ...string) metadata.Show {
	sh := metadata.Show{Source: "tmdb", Name: "Lab Show", Year: 2025}
	if len(source) > 0 {
		sh.Source = source[0]
	}
	for i, n := range []string{"Return", "Middle", "Third Time"} {
		sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 2, Number: i + 1, Name: n})
	}
	for n := 1; n <= 12; n++ {
		name := fmt.Sprintf("Story %02d", n)
		switch n {
		case 3:
			name = "Swap One"
		case 4:
			name = "Swap Two"
		case 5, 6:
			name = "Twin Name"
		case 12:
			name = "Long Lost Title"
		}
		sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 3, Number: n, Name: name})
	}
	return sh
}

// dailyLab is a daily show whose episodes are found by their air day.
func dailyLab() metadata.Show {
	return metadata.Show{Source: "tmdb", Name: "Daily Lab", Year: 2020, Episodes: []metadata.Episode{
		{Season: 29, Number: 1, Name: "Opening Night", AirDay: "2024-01-04"},
		{Season: 29, Number: 2, Name: "Guest Night", AirDay: "2024-01-05"},
		{Season: 29, Number: 3, Name: "Late Show", AirDay: "2024-01-06"},
	}}
}

// fireIce has one episode whose name holds " + ".
func fireIce() metadata.Show {
	return metadata.Show{Source: "tmdb", Name: "Lab Show", Year: 2025, Episodes: []metadata.Episode{
		{Season: 4, Number: 1, Name: "Fire + Ice"}, {Season: 4, Number: 2, Name: "Fire"},
		{Season: 4, Number: 3, Name: "Ice"}, {Season: 4, Number: 4, Name: "Other Story"},
	}}
}

type fileWant struct {
	eps   []string
	check string
	why   string // a part of the reason a file is left alone
}

// TestMapEpisodeFilesIdentity is the table of files Sonarr (or a fansub
// group) named, adopted on TheTVDB and on a TMDB layout: each file lands
// on the episode its name says, or is left alone with a reason. A file is
// never put on an episode that is not surely its own.
func TestMapEpisodeFilesIdentity(t *testing.T) {
	cases := []struct {
		name  string
		show  metadata.Show
		order string
		want  map[string]fileWant
	}{
		{"One Piece S16E12 on TMDB goes by its name", onePiece("tmdb"), "absolute", map[string]fileWant{
			"One Piece - S16E12 - 591 - Chopper Enraged [HDTV-1080p].mkv": {eps: []string{"S16E13"}, check: checkByName}}},
		{"double episode on TheTVDB", lost(false), "aired", map[string]fileWant{
			"Lost (2004) - S01E01-E02 - Pilot (1) + Pilot (2) [Bluray-1080p].mkv": {eps: []string{"S01E01", "S01E02"}, check: checkAgree},
			"Lost (2004) - S01E03 - Tabula Rasa [Bluray-1080p].mkv":               {eps: []string{"S01E03"}, check: checkAgree}}},
		{"double episode on a merged layout", lost(true), "aired", map[string]fileWant{
			"Lost (2004) - S01E01-E02 - Pilot (1) + Pilot (2) [Bluray-1080p].mkv": {why: "this file's numbers alone place nothing"},
			"Lost (2004) - S01E03 - Tabula Rasa [Bluray-1080p].mkv":               {eps: []string{"S01E02"}, check: checkByName}}},
		{"swapped pair", labSeasons(), "aired", map[string]fileWant{
			"Lab Show - S03E03 - Swap Two [HDTV-720p].mkv": {eps: []string{"S03E04"}, check: checkByName},
			"Lab Show - S03E04 - Swap One [HDTV-720p].mkv": {eps: []string{"S03E03"}, check: checkByName}}},
		{"number the show lacks, unique name", labSeasons(), "aired", map[string]fileWant{
			"Lab Show - S03E33 - Long Lost Title [HDTV-720p].mkv": {eps: []string{"S03E12"}, check: checkByName}}},
		{"daily by air day", dailyLab(), "daily", map[string]fileWant{
			"Daily Lab - 2024-01-05 - Guest Night [WEBDL-1080p].mkv": {eps: []string{"S29E02"}, check: checkAgree},
			"Daily.Lab.2024.01.04.1080p.WEB-DL-GRP.mkv":              {eps: []string{"S29E01"}, check: checkNumber}}},
		// What is left alone, and why.
		{"running number with a name that agrees", cleanAnime(), "absolute", map[string]fileWant{
			"Lab Anime - 05 - Story 05 [HDTV-720p].mkv": {eps: []string{"S01E05"}, check: checkAgree}}},
		{"running number with a name TheTVDB gives no name to check", func() metadata.Show {
			sh := cleanAnime()
			sh.Episodes[5].Name = "TBA"
			return sh
		}(), "absolute", map[string]fileWant{
			"Lab Anime - 05 - Story 05 [HDTV-720p].mkv": {why: "running number 5 is S01E05 on TheTVDB, which gives that episode no name"}}},
		{"daily show a day off", dailyLab(), "daily", map[string]fileWant{
			"Daily Lab - 2024-01-04 - Guest Night [WEBDL-1080p].mkv": {check: checkDisagree, why: "which is S29E02 here"},
			"Daily Lab - 2024-01-05 - Late Show [WEBDL-1080p].mkv":   {check: checkDisagree, why: "which is S29E03 here"},
			"Daily Lab - 2024-01-06 - Jane Doe [WEBDL-1080p].mkv":    {check: checkDisagree, why: "which no episode here is called"}}},
		{"name fits two other episodes", labSeasons(), "aired", map[string]fileWant{
			"Lab Show - S03E01 - Twin Name [HDTV-720p].mkv": {check: checkDisagree, why: `number says S03E01, name says "Twin Name"`}}},
		{"a name like no episode's keeps the numbers on TMDB", labSeasons(), "aired", map[string]fileWant{
			"Lab Show - S02E02 - Old Working Title [HDTV-720p].mkv": {eps: []string{"S02E02"}, check: checkNumber}}},
		{"a name like no episode's keeps the numbers on TheTVDB", labSeasons("tvdb"), "aired", map[string]fileWant{
			"Lab Show - S02E01 - Return [HDTV-720p].mkv":            {eps: []string{"S02E01"}, check: checkAgree},
			"Lab Show - S02E02 - Old Working Title [HDTV-720p].mkv": {eps: []string{"S02E02"}, check: checkNumber},
			"Lab Show - S02E03 - Third Time [HDTV-720p].mkv":        {eps: []string{"S02E03"}, check: checkAgree}}},
		{"special on TMDB by number alone", fmab("tmdb", true), "aired", map[string]fileWant{
			"Fullmetal.Alchemist.Brotherhood.S00E03.1080p.BluRay-GRP.mkv": {why: "S00E03 is a special"}}},
		{"a file by its numbers and one by its name claim one episode", labSeasons(), "aired", map[string]fileWant{
			"Lab Show - S02E02 - Long Lost Title [HDTV-720p] big.mkv": {check: checkDisagree, why: "claims S03E12"},
			"Lab.Show.S03E12.1080p.WEB-DL-GRP.mkv":                    {why: "claims S03E12"}}},
		{"Fire + Ice names one episode, not two", fireIce(), "aired", map[string]fileWant{
			"Lab Show - S04E04 - Fire + Ice [HDTV-720p].mkv": {eps: []string{"S04E01"}, check: checkByName}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { checkMapped(t, c.show, c.order, c.want) })
	}
}

// checkMapped maps the files of want, read biggest first, and checks each
// against want: its episodes, its check and a part of its reason. A file
// with " big" in its name is the biggest.
func checkMapped(t *testing.T, show metadata.Show, order string, want map[string]fileWant) {
	t.Helper()
	var vids []library.AdoptVideo
	size := int64(len(want)+1) << 20
	for _, p := range sortedKeys(want) {
		s := size
		if strings.Contains(p, " big") {
			s = 100 << 20
		}
		vids = append(vids, library.AdoptVideo{Path: p, Size: s})
		size -= 1 << 20
	}
	slices.SortStableFunc(vids, func(a, b library.AdoptVideo) int { return int(b.Size>>20) - int(a.Size>>20) })
	got := map[string]library.AdoptEpisodeFile{}
	for _, f := range mapEpisodeFiles(vids, show, order) {
		got[f.Path] = f
	}
	for p, w := range want {
		f := got[p]
		if !slices.Equal(f.Episodes, w.eps) && (len(f.Episodes) > 0 || len(w.eps) > 0) {
			t.Errorf("%s: episodes %v (%s), want %v", p, f.Episodes, f.Why, w.eps)
		}
		if f.Check != w.check {
			t.Errorf("%s: check %q, want %q", p, f.Check, w.check)
		}
		if w.why != "" && !strings.Contains(f.Why, w.why) {
			t.Errorf("%s: why %q, want it to say %q", p, f.Why, w.why)
		}
		if len(f.Episodes) == 0 && f.Why == "" {
			t.Errorf("%s: left alone with no reason", p)
		}
		if len(f.Keys) != len(f.Episodes) {
			t.Errorf("%s: %d keys for %d episodes", p, len(f.Keys), len(f.Episodes))
		}
	}
}

func sortedKeys(m map[string]fileWant) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Sonarr's names give the episode name and running number after the
// episode numbers; scene names give neither.
func TestFileTitleAndAbsolute(t *testing.T) {
	cases := []struct {
		base, title string
		abs         []int
	}{
		{"Fullmetal Alchemist Brotherhood - S01E21 - 022 - Advance of the Fool [Bluray-1080p]", "Advance of the Fool", []int{22}},
		{"One Piece - 591 - Chopper Enraged [HDTV-1080p]", "Chopper Enraged", []int{591}},
		{"Lost (2004) - S01E01-E02 - Pilot (1) + Pilot (2) [Bluray-1080p]", "Pilot (1) + Pilot (2)", nil},
		{"Show - S01E01-02 - 001-002 - Two Parts WEBDL-1080p Proper", "Two Parts", []int{1, 2}},
		{"Daily Lab - 2024-01-05 - Guest Night [WEBDL-1080p]", "Guest Night", nil},
		{"Copper Valley - S01E02 - The Mill 1080p WEB", "The Mill", nil},
		{"The Lord of the Rings - The Rings of Power - S01E01 - A Shadow of the Past (1080p AMZN WEB-DL DDP 5.1 - HONE)", "A Shadow of the Past", nil},
		{"The Show - S03E33 - Long Lost Title - Part 2 [HDTV-720p]", "Long Lost Title - Part 2", nil},
		{"Show - S01E02 - TBA HDTV-720p", "TBA", nil},
		{"Stargate SG-1 - S02E21 - 1969 [Bluray-1080p]", "1969", nil},
		{"Show - S01E02 - HDTV-720p", "", nil},
		{"Show - S01E02 - 002 - 1080p WEB", "", []int{2}},
		{"Lab.Show.S01E01.Pilot.1080p.WEB-DL-GRP", "", nil},
		{"[SubsPlease] Fullmetal Alchemist Brotherhood - 21 (1080p)", "", nil},
	}
	for _, c := range cases {
		if got := fileTitle(c.base); got != c.title {
			t.Errorf("%s: title %q, want %q", c.base, got, c.title)
		}
		if got := fileAbsolute(c.base); !slices.Equal(got, c.abs) {
			t.Errorf("%s: running number %v, want %v", c.base, got, c.abs)
		}
	}
}

// Names agree in letters and digits alone; one side may leave a part
// number off, and a name cut short agrees with its start.
func TestTitleAgrees(t *testing.T) {
	cases := []struct {
		file, ep string
		want     bool
	}{
		{"Advance of the Fool", "Advance of the Fool", true},
		{"Father's Day", "Fathers Day!", true},
		{"Pokemon Time", "Pokémon Time", true},
		{"Pilot", "Pilot (1)", true},
		{"Pilot (2)", "Pilot", true},
		{"Pilot (1)", "Pilot (2)", false},
		{"Pilot Part 1", "Pilot (1)", true},
		{"Pilot, Part I", "Pilot Part 1", true},
		{"Pilot (Part 2)", "Pilot Pt. 2", true},
		{"Pilot Part Two", "Pilot", true},
		{"Pilot Part II", "Pilot (1)", false},
		{"Pilot Part 1", "Pilot Part One", true},
		{"A Very Long Episode Na...", "A Very Long Episode Name Indeed", true},
		{"Very Long...", "Very Long Episode Name", false},
		{"Burning Island", "Chopper Enraged", false},
		{"TBA", "TBA", false},
		{"Episode 5", "Episode 5", false},
		{"", "Pilot", false},
	}
	for _, c := range cases {
		if got := titleAgrees(c.file, c.ep); got != c.want {
			t.Errorf("titleAgrees(%q, %q) = %v, want %v", c.file, c.ep, got, c.want)
		}
	}
}

// A TMDB show's running numbers are counted by place, so a rescan never
// links a file by one: it waits in Leftover files.
func TestRescanSkipsRunningNumbersCountedByPlace(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	showTree(t, lf.Path)
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt: %+v %v", res, err)
	}
	ep := episodes(t, s, res[0].TitleID)["S02E03"]
	if ep.Abs == nil || *ep.Abs != 5 {
		t.Fatalf("S02E03 running number %v, want 5 counted by place", ep.Abs)
	}
	rel := filepath.ToSlash(filepath.Join("Lab Show (2025)", "Season 2", "[Grp] Lab Show - 05 [1080p].mkv"))
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "a fansub file")
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	var origin string
	if err := s.Read().QueryRow("SELECT origin FROM files WHERE relative_path = ?", rel).Scan(&origin); err != nil || origin != "found" {
		t.Fatalf("file origin %q %v, want found", origin, err)
	}
	var fileID *int64
	if err := s.Read().QueryRow("SELECT file_id FROM slots WHERE id = ?", ep.SlotID).Scan(&fileID); err != nil || fileID != nil {
		t.Fatalf("S02E03 file %v %v: linked by a running number counted by place", fileID, err)
	}
}
