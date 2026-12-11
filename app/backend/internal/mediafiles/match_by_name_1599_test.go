package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// #1599: TMDB numbers The Office season 7 one behind the release names, and
// keeps Four in a Bed's "Kits Coty Glamping" a season earlier. The name in
// the release says which episode it is.
func office1599() []EpisodeRef {
	names := map[int]string{10: "China", 11: "Classy Christmas", 12: "Ultimatum", 13: "The Seminar", 14: "The Search"}
	var eps []EpisodeRef
	for n := 10; n <= 14; n++ {
		eps = append(eps, EpisodeRef{ItemID: int64(700 + n), Season: 7, Episode: n, Name: names[n]})
	}
	return append(eps,
		EpisodeRef{ItemID: 3027, Season: 30, Episode: 27, Name: "Kits Coty Glamping"},
		EpisodeRef{ItemID: 801, Season: 8, Episode: 1, Name: "The List"},
		EpisodeRef{ItemID: 802, Season: 8, Episode: 2, Name: "TBA"},
		EpisodeRef{ItemID: 803, Season: 8, Episode: 3, Name: "Pilot"},
		EpisodeRef{ItemID: 804, Season: 8, Episode: 4, Name: "Pilot"},
		EpisodeRef{ItemID: 805, Season: 8, Episode: 5, Name: "Search"},
	)
}

func TestMatchEpisodesByName1599(t *testing.T) {
	eps := office1599()
	for _, c := range []struct {
		name   string
		want   string // label, or "" for no match
		byName bool
	}{
		// The name is another episode's: it goes there.
		{"The.Office.US.S07E13.Ultimatum.1080p.WEB-DL.DD5.1.H.264-GRP", "S07E12", true},
		{"The.Office.US.S07E12.Classy.Christmas.Part.2.720p.HDTV.x264-GRP", "S07E11", true},
		{"The Office (US) - S07E13 - Ultimatum [WEBDL-1080p]", "S07E12", true},
		// Numbers name no episode; the name names one in another season.
		{"Four.in.a.Bed.S31E27-Kits.Coty.Glamping.720p.HDTV.x264-GRP", "S30E27", true},
		// The name agrees with the numbered episode, or there is none: by number.
		{"The.Office.US.S07E13.The.Seminar.1080p.WEB-DL-GRP", "S07E13", false},
		{"The.Office.US.S07E13.Seminar.1080p.WEB-DL-GRP", "S07E13", false},
		{"The.Office.US.S07E13.1080p.WEB-DL.DD5.1.H.264-GRP", "S07E13", false},
		{"The.Office.US.S07E13.PROPER.1080p.WEB-DL-GRP", "S07E13", false},
		// A name matching nothing: by number.
		{"The.Office.US.S07E13.Something.Else.1080p.WEB-DL-GRP", "S07E13", false},
		// The numbered episode's name is a stand-in: the numbers win.
		{"The.Office.US.S08E02.The.List.1080p.WEB-DL-GRP", "S08E02", false},
		// Two episodes share the name: the numbers win.
		{"The.Office.US.S08E01.Pilot.1080p.WEB-DL-GRP", "S08E01", false},
		// Another season needs the whole name: "Search" is not "The Search".
		{"The.Office.US.S08E01.The.Search.1080p.WEB-DL-GRP", "S08E01", false},
		{"The.Office.US.S07E13.Search.1080p.WEB-DL-GRP", "S07E13", false},
		// Numbers name no episode and the name names none: still refused.
		{"The.Office.US.S09E01.Ultimatum.Again.1080p.WEB-DL-GRP", "", false},
	} {
		p := releasename.Parse(c.name, releasename.Hints{})
		got, why := MatchEpisodes(p, "aired", eps)
		label := ""
		if len(got) == 1 {
			label = got[0].Label()
		} else if len(got) > 1 {
			label = "many"
		}
		if label != c.want {
			t.Errorf("%s: %q (%s), want %q", c.name, label, why, c.want)
			continue
		}
		if len(got) == 1 && ByName(p, got[0]) != c.byName {
			t.Errorf("%s: by name %v, want %v", c.name, !c.byName, c.byName)
		}
	}
}

// Packs and multi-episode names keep their numbers whatever words follow.
func TestMatchEpisodesByNamePacks1599(t *testing.T) {
	eps := office1599()
	for _, c := range []struct {
		name string
		n    int
	}{
		{"The.Office.US.S07E12E13.Ultimatum.1080p.WEB-DL-GRP", 2},
		{"The.Office.US.S07.Ultimatum.1080p.WEB-DL-GRP", 5},
	} {
		got, why := MatchEpisodes(releasename.Parse(c.name, releasename.Hints{}), "aired", eps)
		if len(got) != c.n {
			t.Errorf("%s: %d episodes (%s), want %d", c.name, len(got), why, c.n)
		}
	}
}
