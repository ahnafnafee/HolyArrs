package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A Release of one part of a story goes to that part, however the details
// source writes the part number (#2967).
func TestMatchEpisodesByName2967(t *testing.T) {
	var eps []EpisodeRef
	for i, e := range []struct {
		s, n int
		name string
	}{
		{11, 9, "More Crap"}, {11, 10, "Imaginationland"}, {11, 11, "Imaginationland, Episode II"}, {11, 12, "Imaginationland, Episode III"},
		{6, 4, "Dreamland (1)"}, {6, 5, "Dreamland II (2)"},
		{1, 5, "World War II (1)"}, {1, 6, "World War II (2)"},
		{2, 5, "You and I (1)"}, {2, 6, "You and I (2)"},
		{4, 2, "Quarry (1)"}, {4, 3, "Quarry (2)"}, {4, 4, "Quarry II (1)"}, {4, 5, "Quarry II (2)"},
		{3, 4, "Harbour"}, {3, 5, "Harbour II"},
	} {
		eps = append(eps, EpisodeRef{ItemID: int64(i + 1), Season: e.s, Episode: e.n, Name: e.name})
	}
	for name, want := range map[string]string{
		"Show.S11E11.Imaginationland.Part.2.1080p.WEB-GRP": "S11E11",
		"Show.S11E12.Imaginationland.1080p.WEB-GRP":        "S11E12",
		// The number is off, or names no episode: the very same name wins.
		"Show.S11E09.Imaginationland.1080p.WEB-GRP":        "S11E10",
		"Show.S11E40.Imaginationland.1080p.WEB-GRP":        "S11E10",
		"Show.S11E09.Imaginationland.Part.3.1080p.WEB-GRP": "S11E12",
		"Show.S11E12.Imaginationland.Part.2.1080p.WEB-GRP": "S11E11",
		"Show.S06E04.Dreamland.Part.2.1080p.WEB-GRP":       "S06E05",
		"Show.S06E05.Dreamland.II.1080p.WEB-GRP":           "S06E05",
		"Show.S01E05.World.War.II.1080p.WEB-GRP":           "S01E05",
		"Show.S01E06.World.War.II.1080p.WEB-GRP":           "S01E06",
		"Show.S01E06.World.War.II.Part.2.1080p.WEB-GRP":    "S01E06",
		"Show.S02E05.You.and.I.1080p.WEB-GRP":              "S02E05",
		"Show.S02E06.You.and.I.1080p.WEB-GRP":              "S02E06",
		// A sequel in parts of its own, with a number that is off.
		"Show.S04E03.Quarry.II.Part.2.1080p.WEB-GRP":  "S04E05",
		"Show.S04E05.Quarry.Part.2.1080p.WEB-GRP":     "S04E03",
		"Show.S04E05.Quarry.II.Part.2.1080p.WEB-GRP":  "S04E05",
		"Show.S03E05.Harbour.II.Part.2.1080p.WEB-GRP": "S03E05",
	} {
		got, why := MatchEpisodes(releasename.Parse(name, releasename.Hints{}), "aired", eps)
		if len(got) != 1 || got[0].Label() != want {
			t.Errorf("%s: %v (%s), want %s", name, got, why, want)
		}
	}
}
