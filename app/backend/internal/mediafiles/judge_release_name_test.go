package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// Anime-group names (#1977): "[Group]" first, tags in brackets, no year.
func TestMatchTitleAnimeGroupNames(t *testing.T) {
	lib := []TitleRef{
		{ID: 1, Name: "Angel Cop", Year: 1989, OriginalLanguage: "ja"},
		{ID: 2, Name: "Patlabor EZY File 1", Year: 2026, OriginalLanguage: "ja"},
		{ID: 3, Name: "Patlabor EZY File 2", Year: 2026, OriginalLanguage: "ja"},
		{ID: 4, Name: "Ghost in the Shell: SAC_2045 Saigo no Ningen", Year: 2023, OriginalLanguage: "ja",
			Aliases: []string{"Ghost in the Shell: SAC_2045 The Last Human"}},
		{ID: 5, Name: "Stray Dog: Kerberos Panzer Cops", Year: 1991, OriginalLanguage: "ja", Aliases: []string{"ケルベロス 地獄の番犬"}},
		{ID: 6, Name: "Ichi the Killer: Episode Zero", Year: 2002, OriginalLanguage: "ja",
			Aliases: []string{"Koroshiya 1: The Animation Episode 0"}},
		{ID: 7, Name: "Genesis", Year: 2002, OriginalLanguage: "en"},
		{ID: 8, Name: "Scary", Year: 2000, OriginalLanguage: "en"},
	}
	cases := []struct {
		name string
		id   int64
		conf releasename.Conf
	}{
		{"[FckDubs] Angel Cop [BD][1080p][Dual Audio][h265]", 1, releasename.Guess},
		{"[Headset] PATLABOR EZY File 2 [BD 1080p HEVC Opus].mkv", 3, releasename.Guess},
		{"Angel Cop (BDRip 1440x1080p x265 HEVC FLACx2 2.0x2)(Dual Audio)[sxales]", 1, releasename.Guess},
		{"Angel Cop - CUSTOM BDRIP - VF VOSTFR - 1080p x265 FLAC", 1, releasename.Guess},
		{"PATLABOR EZY File 1 Sub [MovingLines][ProtoMekka][BD][h265] v2", 2, releasename.Guess},
		{"GHOST IN THE SHELL SAC 2045 THE LAST HUMAN MOVIE [BDrip] 1080p", 4, releasename.Guess},
		{"ケルベロス 地獄の番犬 Kerberos Panzer Cops (1991) 1080p WEB", 5, releasename.Sure},
		{"Koroshiya 1 The Animation Episode 0 (Ichi the Killer).2002.VOSTFR.DVDREMUX.AC3-GundamGuy", 6, releasename.Sure},
		{"Koroshiya 1 The Animation Episode 0 (Ichi the Killer Episode 0)", 6, releasename.Guess},
		// Other movies stay unmatched.
		{"[Grp] Angel Cop 2 [BD][1080p]", 0, ""},
		{"[Grp] Angel Cop Returns [BD][1080p]", 0, ""},
		{"Angel Cop (Part 2) [BD][1080p]", 0, ""},
		{"Angel Cop (The Final Mission) 1989 1080p BluRay", 0, ""},
		{"[Grp] Angel Cop [BD][1080p] (2015)", 0, ""},
		{"Kerberos Panzer Cops (1991) 1080p WEB", 0, ""},
		{"Genesis.of.Evil.2002.1080p.BluRay", 0, ""},
		{"Scary Movie 2000 1080p BluRay", 0, ""},
		{"Ghost in the Shell [Arise] [BD][1080p]", 0, ""},
		{"Angel Cop [Remake][BD]", 0, ""},
		{"[Grp] Angel Cop [Returns] [BD][1080p]", 0, ""},
		{"[Grp] Angel Cop Sub [Grp][Grp2] v2", 1, releasename.Guess},
		// No year: the matcher alone never takes it; a search for the movie may (sources).
		{"Genesis [1080p]", 7, releasename.Guess},
	}
	for _, c := range cases {
		m := MatchTitle(releasename.Parse(c.name, releasename.Hints{}), lib)
		var id int64
		var conf releasename.Conf
		if m.Title != nil {
			id, conf = m.Title.ID, m.Conf
		}
		if id != c.id || conf != c.conf {
			t.Errorf("%s: Title %d %q, want %d %q (%s)", c.name, id, conf, c.id, c.conf, m.Detail)
		}
	}
}
