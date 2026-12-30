package mediafiles

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// Namesakes left out of the library no longer make a Release name ambiguous;
// the year still picks first, also when it picks a left-out one (#2773).
func TestMatchAlbumLeftOutNamesakes(t *testing.T) {
	studio := AlbumRef{PartID: 1, Name: "Ring Ring", Year: 1973}
	single := AlbumRef{PartID: 2, Name: "Ring Ring", Year: 1973, LeftOut: true}
	later := AlbumRef{PartID: 3, Name: "Ring Ring", Year: 2001, LeftOut: true}
	abba := []AlbumRef{studio, single, later}
	both := []AlbumRef{studio, {PartID: 2, Name: "Ring Ring", Year: 1973}}
	allOut := []AlbumRef{single, later}
	concert := []AlbumRef{studio, {PartID: 4, Name: "Ring Ring", Year: 1979, LeftOut: true, Live: true}}
	undated := []AlbumRef{{PartID: 1, Name: "Ring Ring"}, later}
	cases := []struct {
		name   string
		albums []AlbumRef
		part   int64  // 0: refused
		text   string // in the warning or the reason
	}{
		{"ABBA - Ring Ring [FLAC]", abba, 1, ""},
		{"ABBA - Ring Ring (1973) [FLAC]", abba, 1, ""},
		{"ABBA - Ring Ring (1974) [FLAC]", abba, 1, "came out in 1973"},
		{"ABBA - Ring Ring (2014) [FLAC]", abba, 1, "came out in 1973"},
		// The year names the left-out one: it is that one, not the studio album.
		{"ABBA - Ring Ring (2001) [FLAC]", abba, 3, ""},
		{"ABBA - Ring Ring (2002) [FLAC]", abba, 3, "came out in 2001"},
		// A name that says live is not taken for the studio album.
		{"ABBA - Ring Ring (Live) [FLAC]", concert, 0, "2 albums are called"},
		{"ABBA - Ring Ring (Live) (1979) [FLAC]", concert, 4, ""},
		{"ABBA - Ring Ring [FLAC]", concert, 1, ""},
		// Two in the library are still refused.
		{"ABBA - Ring Ring [FLAC]", both, 0, "2 albums are called"},
		{"ABBA - Ring Ring (1973) [FLAC]", both, 0, "2 albums are called"},
		// An album with no date never "came out in 0".
		{"ABBA - Ring Ring (1974) [FLAC]", undated, 1, ""},
		// Only left-out namesakes: as before.
		{"ABBA - Ring Ring [FLAC]", allOut, 0, "2 albums are called"},
		{"ABBA - Ring Ring (1973) [FLAC]", allOut, 2, ""},
	}
	for _, c := range cases {
		p := releasename.Parse(c.name, releasename.Hints{Music: true})
		a, warn, why := MatchAlbum(p, "ABBA", c.albums)
		got := int64(0)
		if a != nil {
			got = a.PartID
		}
		if got != c.part || !strings.Contains(warn+why, c.text) || strings.Contains(warn, "in 0") {
			t.Errorf("%s: album %d (%q %q), want %d with %q", c.name, got, warn, why, c.part, c.text)
		}
	}
}
