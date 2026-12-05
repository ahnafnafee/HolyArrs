package releasename

import "testing"

func TestYearAfterLanguageWord(t *testing.T) {
	p := Parse("Buck.Der.wahre.Pferdefluesterer.German.2011.DL.1080p.BluRay.x264-GRP.mkv", Hints{})
	if p.Year.Value != 2011 || p.Title.Value != "Buck Der wahre Pferdefluesterer" || p.Resolution.Value != 1080 {
		t.Fatalf("%+v", p)
	}
	for _, n := range []string{"Movie.German.DL.2011.1080p.mkv", "Movie.MULTi.2011.1080p.mkv", "Movie.French.2011.mkv"} {
		if q := Parse(n, Hints{}); q.Year.Value != 2011 || q.Title.Value != "Movie" {
			t.Errorf("%s: %+v %+v", n, q.Title, q.Year)
		}
	}
	for _, n := range []string{"French.Kiss.1995.1080p.mkv", "Hindi.Medium.2017.1080p.mkv"} {
		if q := Parse(n, Hints{}); q.Year.Value == 0 || q.Title.Value == "" || len(q.Languages) != 0 {
			t.Errorf("title language word: %s %+v", n, q)
		}
	}
	if q := Parse("Movie.German.1080p.2011.x264-GRP.mkv", Hints{}); q.Year.Value != 0 {
		t.Fatalf("year after a non-language tag: %+v", q.Year)
	}
}
