package mediafiles

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// An expanded or deluxe edition that MusicBrainz keeps under the album (a
// Pressing with its own name) matches that album, never another one.
func TestMatchAlbumByEditionName(t *testing.T) {
	albums := []AlbumRef{
		{PartID: 1, Name: "The Great Divide", Year: 2026, Editions: []string{"The Great Divide", "The Great Divide (Target Exclusive)", "The Great Divide: The Last Of The Bugs"}},
		{PartID: 2, Name: "Stick Season", Year: 2022, Editions: []string{"Stick Season", "Stick Season (We'll All Be Here Forever)", "Stick Season: We'll All Be Here Forever"}},
		{PartID: 3, Name: "Live From The Great Divide", Year: 2026},
	}
	cases := []struct {
		name string
		part int64
		edit bool // the match came through an edition name
	}{
		{"Noah Kahan - The Great Divide: The Last of the Bugs (2026) [FLAC]", 1, true},
		{"Noah Kahan - The Great Divide The Last Of The Bugs (2026) [24bit-48kHz FLAC]", 1, true},
		{"Noah.Kahan-The.Great.Divide.The.Last.Of.The.Bugs-WEB-2026-GRP", 1, true},
		// The bracket is read as an edition tag, so the album name itself matches.
		{"Noah Kahan - Stick Season (We'll All Be Here Forever) (2022) [MP3 320]", 2, false},
		{"Noah Kahan - Stick Season: We'll All Be Here Forever (2023) [MP3 320]", 2, true},
		// The album's own name still wins, and other albums are untouched.
		{"Noah Kahan - The Great Divide (2026) [FLAC]", 1, false},
		{"Noah Kahan - Live From The Great Divide (2026) [FLAC]", 3, false},
	}
	for _, c := range cases {
		p := releasename.Parse(c.name, releasename.Hints{Music: true})
		a, warn, why := MatchAlbum(p, "Noah Kahan", albums)
		if a == nil || a.PartID != c.part {
			t.Errorf("%s: album %+v (%s), want %d", c.name, a, why, c.part)
			continue
		}
		if got := strings.Contains(warn, "edition"); got != c.edit {
			t.Errorf("%s: warning %q, edition note want %v", c.name, warn, c.edit)
		}
	}
	// A name that is no album and no edition is still refused.
	p := releasename.Parse("Noah Kahan - The Great Escape (2026) [FLAC]", releasename.Hints{Music: true})
	if a, _, why := MatchAlbum(p, "Noah Kahan", albums); a != nil || !strings.Contains(why, "no album called") {
		t.Errorf("unknown album matched %+v (%s)", a, why)
	}
	// Two albums listing the same edition name in the same year are refused, not guessed.
	two := []AlbumRef{{PartID: 1, Name: "A", Year: 2020, Editions: []string{"Shared Deluxe"}}, {PartID: 2, Name: "B", Year: 2020, Editions: []string{"Shared Deluxe"}}}
	p = releasename.Parse("Noah Kahan - Shared Deluxe (2020) [FLAC]", releasename.Hints{Music: true})
	if a, _, why := MatchAlbum(p, "Noah Kahan", two); a != nil || why == "" {
		t.Errorf("shared edition matched %+v", a)
	}
}
