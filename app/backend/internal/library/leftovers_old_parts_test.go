package library

import (
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func oldHalf(day, title string, season, number int) OldEpisode {
	return OldEpisode{Season: season, Number: number, AirDate: day, Title: title}
}

// An old app lists the halves of an episode as episodes of their own, marked
// "(1)" and "(2)"; the details source here has the one episode.
func TestSameEpisodeIgnoresPartMarks(t *testing.T) {
	eps := []mediafiles.Item{hereEp(1, "2007-10-11", "Launch Party"), hereEp(2, "2007-10-18", "Money (Part 1)")}
	idx := indexEpisodes(eps)
	for _, c := range []struct {
		old  OldEpisode
		want int64
	}{
		{oldHalf("2007-10-11", "Launch Party (1)", 4, 5), 1},
		{oldHalf("2007-10-11", "Launch Party (2)", 4, 6), 1},
		{oldHalf("2007-10-11", "Launch Party, Part Two", 4, 6), 1},
		{oldHalf("2007-10-18", "Money", 4, 7), 2},
		{oldHalf("2007-10-18", "Money (2)", 4, 8), 0},        // here it is part 1
		{oldHalf("2007-10-18", "Launch Party (1)", 4, 5), 0}, // another day
	} {
		if got, _ := sameEpisode(c.old, idx, map[string]int{}); got != c.want {
			t.Errorf("%q on %s: got %d, want %d", c.old.Title, c.old.AirDate, got, c.want)
		}
	}
}

// The Office shape: Sonarr has a file for each half, here the show has one
// episode, and an earlier import put the files on episodes by their numbers.
// The first half of each takes its episode and the second half waits.
func TestPlanOldEpisodesHalvesOfOneEpisode(t *testing.T) {
	eps := []mediafiles.Item{
		hereEp(1, "2007-09-27", "Fun Run"),
		hereEp(2, "2007-10-04", "Dunder Mifflin Infinity"),
		hereEp(3, "2007-10-11", "Launch Party"),
		hereEp(4, "2008-05-15", "Goodbye Toby"),
	}
	old := map[string][]OldEpisode{
		"fun1.mkv":  {oldHalf("2007-09-27", "Fun Run (1)", 4, 1)},
		"fun2.mkv":  {oldHalf("2007-09-27", "Fun Run (2)", 4, 2)},
		"dmi1.mkv":  {oldHalf("2007-10-04", "Dunder Mifflin Infinity (1)", 4, 3)},
		"dmi2.mkv":  {oldHalf("2007-10-04", "Dunder Mifflin Infinity (2)", 4, 4)},
		"lp1.mkv":   {oldHalf("2007-10-11", "Launch Party (1)", 4, 5)},
		"lp2.mkv":   {oldHalf("2007-10-11", "Launch Party (2)", 4, 6)},
		"toby1.mkv": {oldHalf("2008-05-15", "Goodbye, Toby (1)", 4, 18)},
		"toby2.mkv": {oldHalf("2008-05-15", "Goodbye, Toby (2)", 4, 19)},
	}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var files []mediafiles.File
	for i, n := range []string{"fun1", "fun2", "dmi1", "dmi2", "lp1", "lp2", "toby1", "toby2"} {
		f := mediafiles.File{ID: int64(i + 1), RelativePath: "Season 4/" + n + ".mkv", Origin: "adopted", CreatedAt: at, UpdatedAt: at}
		files = append(files, f)
	}
	// Numbers put fun1 on Fun Run, fun2 on DMI, dmi1 on Launch Party, dmi2
	// nowhere; lp and toby halves wait.
	held := map[int64][]int64{1: {1}, 2: {2}, 3: {3}}
	files[3].Origin, files[4].Origin, files[5].Origin, files[6].Origin, files[7].Origin = "found", "found", "found", "found", "found"
	want, free := planOldEpisodes(files, old, eps, held, false)
	got := map[int64]int64{}
	for _, w := range want {
		got[w.FileID] = w.EpisodeIDs[0]
	}
	if !slices.Equal(free, []int64{2, 3}) && !slices.Equal(free, []int64{3, 2}) {
		t.Errorf("freed %v, want the files on another episode's place (2 and 3)", free)
	}
	wantPlaced := map[int64]int64{3: 2, 5: 3, 7: 4} // dmi1, lp1, toby1
	if len(got) != len(wantPlaced) {
		t.Fatalf("placed %v, want %v", got, wantPlaced)
	}
	for f, e := range wantPlaced {
		if got[f] != e {
			t.Errorf("file %d placed on %d, want %d (all: %v)", f, got[f], e, got)
		}
	}
}

// Once the first halves hold their episodes, planning again changes nothing.
func TestPlanOldEpisodesHalvesAgain(t *testing.T) {
	eps := []mediafiles.Item{hereEp(1, "2007-10-11", "Launch Party")}
	old := map[string][]OldEpisode{
		"lp1.mkv": {oldHalf("2007-10-11", "Launch Party (1)", 4, 5)},
		"lp2.mkv": {oldHalf("2007-10-11", "Launch Party (2)", 4, 6)},
	}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	files := []mediafiles.File{
		{ID: 1, RelativePath: "s/lp1.mkv", Origin: "adopted", CreatedAt: at, UpdatedAt: at},
		{ID: 2, RelativePath: "s/lp2.mkv", Origin: "found", CreatedAt: at, UpdatedAt: at},
	}
	want, free := planOldEpisodes(files, old, eps, map[int64][]int64{1: {1}}, false)
	if len(want) != 0 || len(free) != 0 {
		t.Errorf("want %v, free %v", want, free)
	}
}

// Files of one name on one day that are not marked as halves are not told
// apart, and neither is a half-marked file with a whole one.
func TestPlanOldEpisodesNotHalves(t *testing.T) {
	eps := []mediafiles.Item{hereEp(1, "2020-01-22", "Delta")}
	files := []mediafiles.File{{ID: 1, RelativePath: "s/a.mkv"}, {ID: 2, RelativePath: "s/b.mkv"}}
	for name, old := range map[string]map[string][]OldEpisode{
		"unmarked":  {"a.mkv": {oldHalf("2020-01-22", "Delta", 1, 1)}, "b.mkv": {oldHalf("2020-01-22", "Delta", 1, 2)}},
		"one whole": {"a.mkv": {oldHalf("2020-01-22", "Delta (1)", 1, 1)}, "b.mkv": {oldHalf("2020-01-22", "Delta", 1, 2)}},
		"same part": {"a.mkv": {oldHalf("2020-01-22", "Delta (1)", 1, 1)}, "b.mkv": {oldHalf("2020-01-22", "Delta (1)", 1, 1)}},
	} {
		if want, free := planOldEpisodes(files, old, eps, nil, false); len(want) != 0 || len(free) != 0 {
			t.Errorf("%s: want %v, free %v", name, want, free)
		}
	}
}

// A double-length file the old app lists as two episodes is the one episode
// here. A file on a special of the same name and day is on it too.
func TestPlanOldEpisodesDoubleLengthAndSpecial(t *testing.T) {
	special := numbered(2, 0, 19, "2010-06-20", "Partial Terms of Endearment")
	eps := []mediafiles.Item{hereEp(1, "2011-05-19", "Search Committee"), special}
	old := map[string][]OldEpisode{
		"sc.mkv": {oldHalf("2011-05-19", "Search Committee (1)", 7, 25), oldHalf("2011-05-19", "Search Committee (2)", 7, 26)},
		"fg.mkv": {oldHalf("2010-06-20", "Partial Terms of Endearment", 8, 21)},
	}
	files := []mediafiles.File{{ID: 1, RelativePath: "s/sc.mkv"}, {ID: 2, RelativePath: "s/fg.mkv"}}
	want, free := planOldEpisodes(files, old, eps, nil, false)
	if len(free) != 0 || len(want) != 2 || want[0].EpisodeIDs[0] != 1 || len(want[0].EpisodeIDs) != 1 || want[1].EpisodeIDs[0] != 2 {
		t.Errorf("want %+v, free %v", want, free)
	}
	// Placed, planning again leaves them.
	if want, free := planOldEpisodes(files, old, eps, map[int64][]int64{1: {1}, 2: {2}}, false); len(want) != 0 || len(free) != 0 {
		t.Errorf("again: want %v, free %v", want, free)
	}
}

// Two parts of one day that are two episodes on both sides stay apart: the
// name with its part number comes first. A part whose other half alone is
// here is not that half.
func TestSameEpisodePartsKeptApart(t *testing.T) {
	both := indexEpisodes([]mediafiles.Item{hereEp(1, "2020-05-01", "Finale (1)"), hereEp(2, "2020-05-01", "Finale (2)")})
	other := indexEpisodes([]mediafiles.Item{hereEp(1, "2020-05-01", "Finale, Part One"), hereEp(2, "2020-05-01", "Finale, Part Two")})
	first := indexEpisodes([]mediafiles.Item{hereEp(1, "2020-05-01", "Finale (1)")})
	second := indexEpisodes([]mediafiles.Item{hereEp(2, "2020-05-01", "Finale (2)")})
	unnamed := indexEpisodes([]mediafiles.Item{numbered(1, 1, 1, "2020-05-01", "Pilot"), numbered(2, 1, 2, "2020-05-01", "Episode 2")})
	heist := indexEpisodes([]mediafiles.Item{numbered(1, 1, 1, "2020-05-01", "Episode 1"), numbered(2, 1, 2, "2020-05-01", "Heist")})
	words := indexEpisodes([]mediafiles.Item{hereEp(1, "2020-05-01", "Counter"), hereEp(2, "2020-05-01", "Ram")})
	for _, c := range []struct {
		eps   episodeIndex
		title string
		want  int64
	}{
		{both, "Finale (1)", 1}, {both, "Finale (2)", 2}, {both, "Finale", 0},
		{other, "Finale (1)", 1}, {other, "Finale (2)", 2},
		{first, "Finale (2)", 0}, {first, "Finale", 1}, {second, "Finale", 0},
		{unnamed, "Pilot (1)", 1}, {unnamed, "Pilot (2)", 2}, {heist, "Heist (1)", 1}, {heist, "Heist (2)", 2},
		{words, "Counterpart 2", 0}, {words, "Rampart One", 0},
	} {
		// The old app numbers the parts S01E01 and S01E02.
		number := max(1, releasename.FormOf(c.title).Part)
		if got, _ := sameEpisode(oldHalf("2020-05-01", c.title, 1, number), c.eps, map[string]int{}); got != c.want {
			t.Errorf("%q: got %d, want %d", c.title, got, c.want)
		}
	}
}

// A file with only the second half is not the episode and waits, also when
// the first half is not there; one with both halves, or the first, takes it.
func TestPlanOldEpisodesLoneHalf(t *testing.T) {
	eps := []mediafiles.Item{hereEp(1, "2007-10-11", "Launch Party")}
	one, two := oldHalf("2007-10-11", "Launch Party (1)", 4, 5), oldHalf("2007-10-11", "Launch Party (2)", 4, 6)
	for name, c := range map[string]struct {
		holds  []OldEpisode
		placed bool
	}{"second": {[]OldEpisode{two}, false}, "first": {[]OldEpisode{one}, true}, "both": {[]OldEpisode{one, two}, true}} {
		want, free := planOldEpisodes([]mediafiles.File{{ID: 1, RelativePath: "s/lp.mkv"}}, map[string][]OldEpisode{"lp.mkv": c.holds}, eps, nil, false)
		if len(want) == 1 != c.placed || len(free) != 0 {
			t.Errorf("%s half: want %+v, free %v", name, want, free)
		}
	}
}

// A double file on two episodes stays on both when the source here names the
// second one otherwise, or not yet: its number and day say it is an episode of
// its own.
func TestPlanOldEpisodesDoubleFileKeepsBothEpisodes(t *testing.T) {
	unnamed := numbered(2, 1, 2, "2020-05-01", "")
	unnamed.Name = nil
	for name, second := range map[string]mediafiles.Item{"another name": numbered(2, 1, 2, "2020-05-01", "Shine"), "no name": unnamed} {
		eps := []mediafiles.Item{numbered(1, 1, 1, "2020-05-01", "Rise"), second}
		old := map[string][]OldEpisode{"r.mkv": {oldHalf("2020-05-01", "Rise (1)", 1, 1), oldHalf("2020-05-01", "Rise (2)", 1, 2)}}
		for _, fresh := range []bool{true, false} {
			at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			files := []mediafiles.File{{ID: 1, RelativePath: "s/r.mkv", Origin: "adopted", CreatedAt: at, UpdatedAt: at}}
			if want, free := planOldEpisodes(files, old, eps, map[int64][]int64{1: {1, 2}}, fresh); len(want) != 0 || len(free) != 0 {
				t.Errorf("%s, fresh %v: want %+v, free %v", name, fresh, want, free)
			}
		}
	}
}
