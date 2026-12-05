package releasename

import (
	"slices"
	"testing"
)

// A language word inside a movie title is a title word when plain words
// follow it up to the year (#1313); a real language tag stays a language.
func TestLanguageWordInsideTitle1313(t *testing.T) {
	cases := []struct {
		name, title string
		year        int
		langs       []string
	}{
		{"The.Italian.Job.2003.1080p.BluRay.HEVC.x265.5.1-BONE", "The Italian Job", 2003, nil},
		{"THE.ITALIAN.JOB.2003.1080p.BluRay.x264-GRP", "THE ITALIAN JOB", 2003, nil},
		{"The Italian Job 2003 1080p WEB-DL", "The Italian Job", 2003, nil},
		{"The.Italian.Job.1969.720p.BluRay.x264-GRP", "The Italian Job", 1969, nil},
		{"The.Italian.Job.2003.ITALIAN.1080p.BluRay.x264-GRP", "The Italian Job", 2003, []string{"it"}},
		{"The.Italian.Job.2003.MULTi.1080p.BluRay.x264-GRP", "The Italian Job", 2003, nil},
		{"The.Italian.Job.2003", "The Italian Job 2003", 0, nil},
		{"The.German.Doctor.2013.1080p.WEB-DL-GRP", "The German Doctor", 2013, nil},
		{"The.English.Patient.1996.1080p.BluRay-GRP", "The English Patient", 1996, nil},
		{"The.French.Connection.1971.1080p.BluRay-GRP", "The French Connection", 1971, nil},
		{"The.Spanish.Prisoner.1997.720p.WEB-GRP", "The Spanish Prisoner", 1997, nil},
		{"French.Kiss.1995.1080p.BluRay-GRP", "French Kiss", 1995, nil},
		// Real language tags keep working.
		{"Movie.German.2011.DL.1080p.BluRay.x264-GRP", "Movie", 2011, []string{"de"}},
		{"Movie.German.DL.2011.1080p.BluRay.x264-GRP", "Movie", 2011, []string{"de"}},
		{"Movie.2011.German.DL.1080p.BluRay.x264-GRP", "Movie", 2011, []string{"de"}},
		{"Movie.FRENCH.1080p.BluRay.x264-GRP", "Movie", 0, []string{"fr"}},
		// A year past next year is not a year: nothing changes.
		{"The.Italian.Job.2999.1080p-GRP", "The", 0, []string{"it"}},
	}
	for _, c := range cases {
		r := Parse(c.name, Hints{})
		if r.Title.Value != c.title || r.Year.Value != c.year || !slices.Equal(nonNil(r.Languages), nonNil(c.langs)) {
			t.Errorf("%s: got %q %d %v, want %q %d %v", c.name, r.Title.Value, r.Year.Value, r.Languages, c.title, c.year, c.langs)
		}
	}
}
