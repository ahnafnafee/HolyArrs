package library

import (
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func oldEp(day, title string) OldEpisode { return OldEpisode{AirDate: day, Title: title} }

func hereEp(id int64, day, name string) mediafiles.Item {
	return mediafiles.Item{ID: id, AirDay: &day, Name: &name}
}

func numbered(id int64, season, number int, day, name string) mediafiles.Item {
	e := hereEp(id, day, name)
	e.Numbers = mediafiles.Numbers{Season: &season, Episode: &number}
	return e
}

// An old episode is one here only when its air day and name leave no doubt.
func TestSameEpisode(t *testing.T) {
	eps := []mediafiles.Item{
		hereEp(1, "2020-01-01", "Pilot"),
		hereEp(2, "2020-01-08", "The Long Night"),
		hereEp(3, "2020-01-15", "Episode 3"),
		hereEp(4, "2021-01-01", "Reunion"),
		hereEp(5, "2022-01-01", "Reunion"),
		hereEp(6, "2023-05-05", "Twice"),
		hereEp(7, "2023-05-05", "Twice"),
		numbered(8, 7, 18, "2015-03-06", "Episode 18"),
		numbered(9, 7, 19, "2015-03-13", "Episode 19"),
		numbered(10, 7, 20, "2015-03-20", "Real Name"),
		numbered(11, 9, 1, "2017-10-01", "Episode 1"),
		numbered(12, 9, 2, "2017-10-01", "Episode 2"),
		numbered(13, 9, 3, "2017-10-08", "Episode 3"),
		numbered(14, 9, 4, "2017-10-09", "Episode 4"),
	}
	cases := []struct {
		name string
		old  OldEpisode
		want int64
		seen int // old episodes with this name, 1 when 0
	}{
		{name: "same day and name", old: oldEp("2020-01-08", "The long night!"), want: 2},
		{name: "a day apart, one such name", old: oldEp("2020-01-09", "The Long Night"), want: 2},
		{name: "two days apart", old: oldEp("2020-01-10", "The Long Night")},
		{name: "a day apart, name only counts", old: oldEp("2020-01-16", "Episode 3")},
		{name: "same day, name only counts", old: oldEp("2020-01-15", "Episode 3"), want: 3},
		{name: "a day apart, name twice in the old list", old: oldEp("2020-01-09", "The Long Night"), seen: 2},
		{name: "same day, another name", old: oldEp("2020-01-08", "Something Else")},
		{name: "name in two seasons, day picks", old: oldEp("2022-01-01", "Reunion"), want: 5},
		{name: "name in two seasons, day off", old: oldEp("2022-01-02", "Reunion")},
		{name: "two episodes fit", old: oldEp("2023-05-05", "Twice")},
		{name: "counted name here, number and day agree", old: OldEpisode{Season: 7, Number: 18, AirDate: "2015-03-06", Title: "Sworkit, Clean Sleep"}, want: 8},
		{name: "counted name here, a day apart", old: OldEpisode{Season: 7, Number: 19, AirDate: "2015-03-14", Title: "Another Name"}, want: 9},
		{name: "counted name here, two days apart", old: OldEpisode{Season: 7, Number: 19, AirDate: "2015-03-15", Title: "Another Name"}},
		{name: "counted name here, other number", old: OldEpisode{Season: 7, Number: 21, AirDate: "2015-03-06", Title: "Another Name"}},
		{name: "real name here, name differs", old: OldEpisode{Season: 7, Number: 20, AirDate: "2015-03-20", Title: "Other Name"}},
		{name: "counted names, two the same night, number picks", old: OldEpisode{Season: 9, Number: 2, AirDate: "2017-10-01", Title: "Night Two"}, want: 12},
		{name: "counted name a day later, another episode on the old day", old: OldEpisode{Season: 9, Number: 3, AirDate: "2017-10-09", Title: "Daily Off"}},
		{name: "season 0 specials are not placed by number", old: OldEpisode{Season: 0, Number: 1, AirDate: "2017-10-01", Title: "Special"}},
		{name: "no numbers in the old list", old: OldEpisode{AirDate: "2015-03-06", Title: "Another Name"}},
		{name: "no day", old: oldEp("", "Pilot")},
		{name: "no name", old: oldEp("2020-01-01", "")},
	}
	for _, c := range cases {
		names := map[string]int{plainName(c.old.Title): max(c.seen, 1)}
		if got, _ := sameEpisode(c.old, indexEpisodes(eps), names); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

// On a fresh import a file on the wrong episode moves or is let go; on a
// show already here only waiting files are placed.
func TestPlanOldEpisodes(t *testing.T) {
	eps := []mediafiles.Item{
		hereEp(1, "2020-01-01", "Alpha"),
		hereEp(2, "2020-01-08", "Bravo"),
		hereEp(3, "2020-01-15", "Charlie"),
		hereEp(4, "2020-01-22", "Delta"),
	}
	waiting := func(id int64, path string) mediafiles.File { return mediafiles.File{ID: id, RelativePath: path} }
	old := map[string][]OldEpisode{
		"moved.mkv":     {oldEp("2020-01-08", "Bravo")},   // sits on Alpha
		"wrong.mkv":     {oldEp("2019-03-01", "Unknown")}, // sits on Charlie, matches nothing
		"right.mkv":     {oldEp("2020-01-01", "Alpha")},   // waits; Alpha is freed
		"twin-a.mkv":    {oldEp("2020-01-22", "Delta")},
		"twin-b.mkv":    {oldEp("2020-01-22", "Delta")},
		"half.mkv":      {oldEp("2020-01-15", "Charlie"), oldEp("2019-01-01", "Nope")},
		"dismissed.mkv": {oldEp("2020-01-15", "Charlie")},
	}
	dismissed := waiting(7, "dismissed.mkv")
	dismissed.LeftoverDismissed = true
	files := []mediafiles.File{
		waiting(1, "s/moved.mkv"), waiting(2, "s/wrong.mkv"), waiting(3, "s/right.mkv"),
		waiting(4, "s/twin-a.mkv"), waiting(5, "s/twin-b.mkv"), waiting(6, "s/half.mkv"), dismissed,
		waiting(8, "s/untracked.mkv"),
	}
	held := map[int64][]int64{1: {1}, 2: {3}, 8: {2}} // untracked is in the way of moved
	placed := func(ms []LeftoverMatch) (out []int64) {
		for _, m := range ms {
			out = append(out, m.FileID, m.EpisodeIDs[0])
		}
		return out
	}
	want, free := planOldEpisodes(files, old, eps, held, true)
	if got := placed(want); !slices.Equal(got, []int64{1, 2, 3, 1}) {
		t.Errorf("fresh placed = %v", got)
	}
	if !slices.Equal(free, []int64{1, 2, 8}) {
		t.Errorf("fresh freed = %v", free)
	}
	want, free = planOldEpisodes(files, old, eps, held, false)
	if got := placed(want); !slices.Equal(got, []int64{3, 1}) || free != nil {
		t.Errorf("again placed = %v, freed = %v", got, free)
	}
}

// A file stays on its episode unless that is surely another one.
func TestAnotherEpisode(t *testing.T) {
	eps := []mediafiles.Item{hereEp(1, "2020-01-01", "Alpha"), hereEp(2, "2020-01-02", "Bravo")}
	for _, c := range []struct {
		name string
		old  OldEpisode
		want bool
	}{
		{"daily show one off", oldEp("2020-01-01", "Guest Name"), true},
		{"a day apart, nothing else that day", oldEp("2020-01-03", "Other words"), false},
		{"far apart", oldEp("2020-03-01", "Guest Name"), true},
		{"same name", oldEp("2020-03-01", "Bravo"), false},
		{"same day", oldEp("2020-01-02", "Autre nom"), false},
		{"a part of it, a day off", oldEp("2020-01-01", "Bravo (2)"), false},
		{"a part of a name of another week", oldEp("2020-01-09", "Bravo (2)"), true},
		{"no day", oldEp("", "Guest Name"), false},
	} {
		if got := anotherEpisode(eps[1], []OldEpisode{c.old}, eps); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

// Importing again corrects only a file nothing touched since adopting put
// it there; a file a person matched stays.
func TestPlanOldEpisodesAgainUntouched(t *testing.T) {
	eps := []mediafiles.Item{hereEp(1, "2020-01-01", "Alpha"), hereEp(2, "2020-01-08", "Bravo")}
	old := map[string][]OldEpisode{"a.mkv": {oldEp("2020-01-08", "Bravo")}, "b.mkv": {oldEp("2020-01-08", "Bravo")}}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	adopted := mediafiles.File{RelativePath: "s/a.mkv", Origin: "adopted"}
	adopted.ID, adopted.CreatedAt, adopted.UpdatedAt = 1, at, at
	byHand := adopted
	byHand.ID, byHand.RelativePath, byHand.UpdatedAt = 2, "s/b.mkv", at.Add(time.Hour)
	want, free := planOldEpisodes([]mediafiles.File{adopted}, old, eps, map[int64][]int64{1: {1}}, false)
	if len(want) != 1 || want[0].EpisodeIDs[0] != 2 || !slices.Equal(free, []int64{1}) {
		t.Errorf("untouched: want %v, free %v", want, free)
	}
	want, free = planOldEpisodes([]mediafiles.File{byHand}, old, eps, map[int64][]int64{2: {1}}, false)
	if len(want) != 0 || len(free) != 0 {
		t.Errorf("by hand: want %v, free %v", want, free)
	}
}

// When most files find no episode by day and name (a daily show dated a
// day off, names written otherwise), nothing is let go for its name alone.
func TestPlanOldEpisodesNotComparable(t *testing.T) {
	eps := []mediafiles.Item{hereEp(1, "2020-01-01", "Guest A"), hereEp(2, "2020-01-02", "Guest B"), hereEp(3, "2020-01-03", "Guest C")}
	old := map[string][]OldEpisode{
		"1.mkv": {oldEp("2019-12-31", "Guest A; Band")},
		"2.mkv": {oldEp("2020-01-01", "Guest B; Band")},
		"3.mkv": {oldEp("2020-01-02", "Guest C; Band")},
	}
	files := []mediafiles.File{{RelativePath: "s/1.mkv"}, {RelativePath: "s/2.mkv"}, {RelativePath: "s/3.mkv"}}
	for i := range files {
		files[i].ID = int64(i + 1)
	}
	want, free := planOldEpisodes(files, old, eps, map[int64][]int64{1: {1}, 2: {2}, 3: {3}}, true)
	if len(want) != 0 || len(free) != 0 {
		t.Errorf("want %v, free %v", want, free)
	}
}

// #2274: a source that names its episodes only "Episode N" still takes the
// old app's files by season and number, double nights included, and a file
// already on its counted episode stays.
func TestPlanOldEpisodesCountedNames(t *testing.T) {
	eps := []mediafiles.Item{
		numbered(1, 9, 1, "2017-10-01", "Episode 1"),
		numbered(2, 9, 2, "2017-10-01", "Episode 2"),
		numbered(3, 9, 3, "2017-10-09", "Episode 3"),
		numbered(4, 9, 4, "2017-10-15", "Episode 4"),
	}
	old := map[string][]OldEpisode{
		"a.mkv": {{Season: 9, Number: 1, AirDate: "2017-10-01", Title: "Pitch One"}},
		"b.mkv": {{Season: 9, Number: 2, AirDate: "2017-10-01", Title: "Pitch Two"}},
		"c.mkv": {{Season: 9, Number: 3, AirDate: "2017-10-08", Title: "Pitch Three"}},
		"d.mkv": {{Season: 9, Number: 4, AirDate: "2017-10-15", Title: "Pitch Four"}},
	}
	files := []mediafiles.File{{ID: 1, RelativePath: "s/a.mkv"}, {ID: 2, RelativePath: "s/b.mkv"}, {ID: 3, RelativePath: "s/c.mkv"}, {ID: 4, RelativePath: "s/d.mkv"}}
	held := map[int64][]int64{4: {4}}
	for _, fresh := range []bool{true, false} {
		want, free := planOldEpisodes(files, old, eps, held, fresh)
		var got []int64
		for _, m := range want {
			got = append(got, m.FileID, m.EpisodeIDs[0])
		}
		if !slices.Equal(got, []int64{1, 1, 2, 2, 3, 3}) || free != nil {
			t.Errorf("fresh=%v: placed %v, freed %v", fresh, got, free)
		}
	}
}
