package releasename

import (
	"strings"
	"testing"
)

// #1718: "(CZ/EN)" kept only Czech. EN, FR, ES, RU, HU and RO count when
// they are listed beside a language the name gives as audio.
func TestListedTwoLetterCodes1718(t *testing.T) {
	for _, c := range []struct{ name, langs string }{
		{"How to Train Your Dragon (2025)(CZ/EN)[1080p][WEB-DL]", "cs en"},
		{"How to Train Your Dragon (2025)(CZ/SK/EN)[1080p][WEB-DL]", "cs sk en"},
		{"How to Train Your Dragon (2025)(CZ.SK.EN)[1080p][WEB-DL]", "cs sk en"},
		{"Movie.Title.2019.EN.CZ.1080p.BluRay-GRP", "en cs"},
		{"Movie.Title.2019.CZ.EN.FR.HU.1080p.BluRay-GRP", "cs en fr hu"},
		{"Movie.Title.2019.PL/RU/RO/ES.1080p.BluRay-GRP", "pl ru ro es"},
		{"Movie.Title.2019.GERMAN.EN.1080p.BluRay-GRP", "de en"},
		// A code on its own may be a word of an episode title.
		{"Show.Name.S01E01.LO.QUE.ES.1080p.WEB-GRP", ""},
		// Alone between tags, EN and ES read as Radarr reads them.
		{"Movie.Title.2019.EN.1080p.BluRay-GRP", "en"},
		{"Movie.Title.2019.1080p.BluRay.ES.x264-GRP", "es"},
		{"Movie.Title.2019.FR.1080p.BluRay-GRP", ""},
		{"Movie.Title.2019.1080p.BluRay.DTS-ES.x264-GRP", ""},
		{"Movie.Title.2019.1080p.BluRay.DTS.ES.6.1-GRP", ""},
		{"Show.Name.S01E01.ES.MUY.BUENO.1080p.WEB-GRP", ""},
		{"Movie.Title.2019.EN.SUBS.1080p.BluRay-GRP", ""},
		// Lower case is never a code.
		{"Movie.Title.2019.CZ.en.1080p.BluRay-GRP", "cs"},
		// Subtitle notes read as before.
		{"Movie.Title.2019.German.EN.Subs.1080p.BluRay-GRP", "de"},
		{"Movie.Title.2019.CZ.EN.SUB.1080p.BluRay-GRP", "cs"},
		{"Movie.Title.2019.Subs.CZ.EN.1080p.BluRay-GRP", ""},
		{"Movie.Title.2019.CZ.Sub.EN.1080p.BluRay-GRP", ""},
		{"Movie.Title.2019.CZ.EN.FR.SUBS.1080p.BluRay-GRP", "cs"},
		{"Movie.Title.2019.Subs.PL.CZ.EN.1080p.BluRay-GRP", "cs"},
		{"Movie.Title.2019.CZ.EN.FR.Titulky.1080p.BluRay-GRP", "cs"},
		{"Movie.2019.Lektor.PL.EN.Napisy.1080p", "pl"},
		{"Movie.Title.2019.CZ.EN.Forced.1080p.BluRay-GRP", "cs"},
		{"Movie.Title.2019.CZ.DTS-ES.1080p.BluRay-GRP", "cs"},
		{"Movie.2019.1080p.HARDSUB.EN.WEB-GRP", ""},
		{"Movie.2019.1080p.HC.EN.WEB-GRP", ""},
		{"IT.2017.1080p.BluRay-GRP", ""},
	} {
		if got := strings.Join(Parse(c.name, Hints{}).Languages, " "); got != c.langs {
			t.Errorf("%s: got %q, want %q", c.name, got, c.langs)
		}
	}
}

// Picking cuts the matched title out of the name and reads it again; the
// codes must still be there.
func TestListedCodesSurviveTitleCut1718(t *testing.T) {
	for _, name := range []string{
		"How to Train Your Dragon (2025)(CZ/EN)[1080p][WEB-DL]",
		"How.to.Train.Your.Dragon.2025.CZ.EN.1080p.WEB-DL",
	} {
		read := Parse(name, Hints{}).Languages
		got := WithoutTitleWords(name, Hints{}, read, "How to Train Your Dragon")
		if strings.Join(got, " ") != "cs en" {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
