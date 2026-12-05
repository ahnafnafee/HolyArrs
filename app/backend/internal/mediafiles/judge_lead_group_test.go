package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// "[Group] Title (Year) [tags]": anime movie names put the group first in
// brackets. The name without the group matches the Title, while a Title that
// is itself bracketed ("[REC]") still matches by its own name.
func TestMatchTitleLeadGroupMovie(t *testing.T) {
	lib := []TitleRef{
		{ID: 1, Name: "Starlight Alchemist the Movie: Gate of Embers", Year: 2005, Kind: "movie"},
		{ID: 2, Name: "[REC]", Year: 2007, Kind: "movie"},
		{ID: 3, Name: "[REC]²", Aliases: []string{"[REC] 2"}, Year: 2009, Kind: "movie"},
	}
	cases := []struct {
		name string
		want int64
	}{
		{"[SubGrp] Starlight Alchemist: The Movie - Gate of Embers (2005) (BD Remux 1080p x264 8-bit TrueHD) [Dual-Audio]", 1},
		{"[Lab Fansub] Starlight Alchemist the Movie: Gate of Embers (2005) [BluRay 1080p x265 10bit Dual Audio AC3 5.1]", 1},
		{"Starlight Alchemist the Movie Gate of Embers 2005 1080p Bluray x264 TrueHD - GRP", 1},
		{"[REC] (2007) 1080p BluRay x264-GRP", 2},
		{"[REC] 2 (2009) 1080p BluRay x264-GRP", 3},
		{"[SubGrp] Unknown Film (2005) [1080p]", 0},
	}
	for _, c := range cases {
		m := MatchTitle(releasename.Parse(c.name, releasename.Hints{}), lib)
		var got int64
		if m.Title != nil {
			got = m.Title.ID
		}
		if got != c.want {
			t.Errorf("%s: matched Title %d, want %d (%s)", c.name, got, c.want, m.Detail)
		}
	}
}
