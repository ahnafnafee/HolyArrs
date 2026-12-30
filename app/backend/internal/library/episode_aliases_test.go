package library

import (
	"maps"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func old(season, number int, day, title string) OldEpisode {
	return OldEpisode{Season: season, Number: number, AirDate: day, Title: title}
}

// The numbers an older app gives become an alias only when nothing else can
// be meant by them.
func TestPlanAliases(t *testing.T) {
	type aliases = map[int64]mediafiles.EpisodeAlias
	toby := numbered(14, 4, 14, "2008-05-08", "Goodbye Toby")
	tobyOld := []OldEpisode{old(4, 14, "2008-05-08", "Goodbye, Toby (1)"), old(4, 15, "2008-05-08", "Goodbye, Toby (2)")}
	inOrder := numbered(1, 1, 4, "2020-01-01", "Four")
	s, e := 1, 3
	inOrder.Numbers.AltSeason, inOrder.Numbers.AltEpisode = &s, &e
	for _, c := range []struct {
		name    string
		here    []mediafiles.Item
		old     []OldEpisode
		want    aliases
		leftOut int
	}{
		{"split, first part has the number", []mediafiles.Item{toby}, tobyOld, aliases{14: {Season: 4, Episode: 14, Through: 15}}, 0},
		{"split, both numbers are other ones", []mediafiles.Item{numbered(24, 7, 24, "2008-05-08", "Goodbye Toby")}, tobyOld, aliases{24: {Season: 4, Episode: 14, Through: 15}}, 0},
		{"a special here", []mediafiles.Item{numbered(2, 0, 19, "2009-09-27", "Dark Side")}, []OldEpisode{old(8, 21, "2009-09-27", "Dark Side")}, aliases{2: {Season: 8, Episode: 21}}, 0},
		{"a part is the next episode's number", []mediafiles.Item{toby, numbered(15, 4, 15, "2008-05-15", "Local Ad")},
			append([]OldEpisode{old(4, 16, "2008-05-15", "Local Ad")}, tobyOld...), aliases{15: {Season: 4, Episode: 16}}, 1},
		{"only the second part is found", []mediafiles.Item{toby}, tobyOld[1:], aliases{}, 1},
		{"goes on another day", []mediafiles.Item{toby}, append([]OldEpisode{old(4, 16, "2008-05-15", "Goodbye, Toby (3)")}, tobyOld...), aliases{}, 1},
		{"parts not in a row", []mediafiles.Item{toby}, []OldEpisode{tobyOld[0], old(4, 17, "2008-05-08", "Goodbye, Toby (2)")}, aliases{}, 1},
		{"parts kept apart here", []mediafiles.Item{numbered(1, 1, 1, "2020-05-01", "Finale (1)"), numbered(2, 1, 2, "2020-05-01", "Finale (2)")},
			[]OldEpisode{old(1, 9, "2020-05-01", "Finale (1)"), old(1, 10, "2020-05-01", "Finale (2)")}, aliases{1: {Season: 1, Episode: 9}, 2: {Season: 1, Episode: 10}}, 0},
		{"one name many times a day", []mediafiles.Item{numbered(1, 1, 1, "2020-05-01", "News")},
			[]OldEpisode{old(1, 1, "2020-05-01", "News"), old(1, 2, "2020-05-01", "News"), old(1, 3, "2020-05-01", "News"), old(1, 4, "2020-05-01", "News"), old(1, 5, "2020-05-01", "News")}, aliases{}, 4},
		{"two here fit", []mediafiles.Item{numbered(1, 1, 1, "2020-01-01", "Same"), numbered(2, 1, 2, "2020-01-01", "Same")}, []OldEpisode{old(1, 3, "2020-01-01", "Same")}, aliases{}, 0},
		{"another day", []mediafiles.Item{toby}, []OldEpisode{old(4, 20, "2008-06-08", "Goodbye, Toby")}, aliases{}, 0},
		{"the number of a chosen order", []mediafiles.Item{inOrder}, []OldEpisode{old(1, 3, "2020-01-01", "Four")}, aliases{}, 0},
		{"no list", []mediafiles.Item{toby}, nil, aliases{}, 0},
	} {
		got, rep := planAliases(c.here, c.old)
		if !maps.Equal(got, c.want) || rep.LeftOut != c.leftOut {
			t.Errorf("%s: %+v left out %d, want %+v and %d", c.name, got, rep.LeftOut, c.want, c.leftOut)
		}
	}
	if _, rep := planAliases([]mediafiles.Item{toby}, tobyOld); rep.Aliased != 1 || !strings.Contains(rep.Note(), "S04E15 on S04E14") {
		t.Errorf("report %+v %q", rep, rep.Note())
	}
}
