package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// "Bø" also answers to "Boe". A Title that is really called "Boe" keeps its
// releases, in either Library order; a year still decides first.
func TestWrittenOutNameNeverTakesAnothersRelease(t *testing.T) {
	title := func(id int64, kind, name string, year int) TitleRef {
		return TitleRef{ID: id, Kind: kind, Name: name, Year: year}
	}
	for _, c := range []struct {
		what, release string
		lib           []TitleRef
		want          int64 // 0: no match
	}{
		{"movie", "Trollet.Paa.Blaabaeroeya.2020.NORWEGiAN.1080p.WEB-DL.H.264-GRP", []TitleRef{title(1, "", "Trollet på Blåbærøya", 2020)}, 1},
		{"show", "Den.Roede.Faerge.S01E01.1080p.WEB-DL-GRP", []TitleRef{title(1, "show", "Den Røde Færge", 2020)}, 1},
		{"music", "Oeyvind_Aas-Fjord-WEB-2020-GRP", []TitleRef{title(1, "artist", "Øyvind Ås", 0)}, 1},
		{"movie, no year", "Boe.1080p.WEB-DL-GRP", []TitleRef{title(1, "", "Boe", 2001), title(2, "", "Bø", 2015)}, 1},
		{"movie, own year", "Boe.2001.1080p.WEB-DL-GRP", []TitleRef{title(1, "", "Boe", 2001), title(2, "", "Bø", 2015)}, 1},
		{"movie, other year", "Boe.2015.1080p.WEB-DL-GRP", []TitleRef{title(1, "", "Boe", 2001), title(2, "", "Bø", 2015)}, 2},
		{"show, no year", "Boe.S01E01.1080p.WEB-DL-GRP", []TitleRef{title(1, "show", "Boe", 2001), title(2, "show", "Bø", 2015)}, 1},
		{"show, other year", "Boe.2015.S01E01.1080p.WEB-DL-GRP", []TitleRef{title(1, "show", "Boe", 2001), title(2, "show", "Bø", 2015)}, 2},
		{"shows of one year", "Boe.2015.S01E01.1080p.WEB-DL-GRP", []TitleRef{title(1, "show", "Boe", 2015), title(2, "show", "Bø", 2015)}, 1},
		{"show, year of neither", "Boe.2010.S01E01.1080p.WEB-DL-GRP", []TitleRef{title(1, "show", "Boe", 2001), title(2, "show", "Bø", 2015)}, 1},
		{"movie, year one off both", "Boe.2002.1080p.WEB-DL-GRP", []TitleRef{title(1, "", "Boe", 2001), title(2, "", "Bø", 2003)}, 1},
		{"show, German", "Gruen.S01E01.1080p.WEB-DL-GRP", []TitleRef{title(1, "show", "Gruen", 2001), title(2, "show", "Grün", 2015)}, 1},
		{"two of one spelling stay unclear", "Boe.S01E01.1080p.WEB-DL-GRP", []TitleRef{title(1, "show", "Boe", 2001), title(2, "show", "Boe", 2015)}, 0},
		{"artist", "Moe-Fjord-WEB-2020-GRP", []TitleRef{title(1, "artist", "moe.", 0), title(2, "artist", "MØ", 0)}, 1},
		{"artist, no clear split", "Moe Fjord 2020 FLAC", []TitleRef{title(1, "artist", "moe.", 0), title(2, "artist", "MØ", 0)}, 1},
		{"artist beside a shorter name", "Blue Oeyster Cult Fjord 1976 FLAC", []TitleRef{title(1, "artist", "Blue Öyster Cult", 0), title(2, "artist", "Gruen", 0)}, 1},
		{"artist whole name beside a shorter one", "Blue Oeyster Cult 1976 FLAC", []TitleRef{title(1, "artist", "Blue Öyster Cult", 0), title(2, "artist", "Blue", 0)}, 1},
		{"artist by another name", "Moe-Fjord-WEB-2020-GRP", []TitleRef{{ID: 1, Kind: "artist", Name: "The Fjord Band", Aliases: []string{"Moe"}}, title(2, "artist", "MØ", 0)}, 1},
		{"artist alone", "Moe-Fjord-WEB-2020-GRP", []TitleRef{title(2, "artist", "MØ", 0)}, 2},
	} {
		kind := releasename.Hints{Music: c.lib[0].Kind == "artist"}
		for range 2 {
			var got int64
			m := MatchTitle(releasename.Parse(c.release, kind), c.lib)
			if m.Title != nil {
				got = m.Title.ID
			}
			if got != c.want {
				t.Errorf("%s: %s with %q first matched %d (%s), want %d", c.what, c.release, c.lib[0].Name, got, m.Detail, c.want)
			}
			if len(c.lib) > 1 {
				c.lib = []TitleRef{c.lib[1], c.lib[0]}
			}
		}
	}
}
