package releasename

import "testing"

func TestEpisodeName1599(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"The.Office.US.S07E13.Ultimatum.1080p.WEB-DL.DD5.1.H.264-GRP", "Ultimatum"},
		{"Four.in.a.Bed.S31E27-Kits.Coty.Glamping.720p.HDTV.x264-GRP", "Kits Coty Glamping"},
		{"Travel.Man.S04E01.New.York.1080p.HDTV.H264-GRP", "New York"},
		{"The.Office.US.S07E13.1080p.WEB-DL.DD5.1.H.264-GRP", ""},
		{"The Office (US) - S07E13 - Ultimatum [WEBDL-1080p]", "Ultimatum"},
		{"Show.S01E02.PROPER.720p.HDTV.x264-GRP", ""},
		{"Show.S01E01E02.Pilot.720p.HDTV.x264-GRP", ""},
	} {
		r := Parse(c.in, Hints{})
		if r.Show == nil {
			t.Fatalf("%s: no show", c.in)
		}
		if r.Show.Name != c.want {
			t.Errorf("%s: name %q, want %q", c.in, r.Show.Name, c.want)
		}
	}
}
