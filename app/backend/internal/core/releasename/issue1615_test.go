package releasename

import "testing"

// #1615: a ".ts" after a video extension is an extension, not telesync.
func TestParseDoubleVideoExtension1615(t *testing.T) {
	for _, n := range []string{"The.Animatrix.2003.1080p.WEB-DL.x264-GRP.mkv.ts", "The.Animatrix.2003.1080p.WEB-DL.x264-GRP.mp4.m2ts"} {
		r := Parse(n, Hints{})
		if r.Title.Value != "The Animatrix" || r.Source.Value != "web_dl" || r.Group.Value != "GRP" {
			t.Errorf("%s: got title %q source %q group %q", n, r.Title.Value, r.Source.Value, r.Group.Value)
		}
	}
	if r := Parse("The.Animatrix.2003.mkv.ts", Hints{}); r.Title.Value != "The Animatrix" || r.Year.Value != 2003 {
		t.Errorf("a bare year before .mkv.ts is the year, got %q %d", r.Title.Value, r.Year.Value)
	}
	if r := Parse("The.Animatrix.2003.ts", Hints{}); r.Year.Value != 2003 || r.Source.Value == "telesync" {
		t.Errorf("a lower-case .ts file is an extension, got year %d source %q", r.Year.Value, r.Source.Value)
	}
	if r := Parse("Show.S01E02.HDTV.x264.ts", Hints{}); r.Source.Value != "tv" {
		t.Errorf("a recorded .ts keeps its own source, got %q", r.Source.Value)
	}
	if r := Parse("Movie.2023.TS.x264-GRP", Hints{}); r.Source.Value != "telesync" {
		t.Errorf("TS inside a name is still telesync, got %q", r.Source.Value)
	}
	if r := Parse("Some.Movie.2023.TS", Hints{}); r.Source.Value != "telesync" {
		t.Errorf("a lone TS is still telesync, got %q", r.Source.Value)
	}
}
