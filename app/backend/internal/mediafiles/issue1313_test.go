package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

func TestLanguageWordInMovieTitle1313(t *testing.T) {
	lib := []TitleRef{{ID: 1, Name: "The Italian Job", Year: 2003}, {ID: 2, Name: "The", Year: 1999}}
	cases := []struct {
		name string
		want int64 // 0: no match
	}{
		{"The.Italian.Job.2003.1080p.BluRay.HEVC.x265.5.1-BONE", 1},
		{"The Italian Job 2003 1080p WEB-DL", 1},
		{"The.Italian.Job.2003.ITALIAN.1080p.BluRay-GRP", 1},
		{"The.1999.1080p.BluRay-GRP", 2},
	}
	for _, c := range cases {
		m := MatchTitle(releasename.Parse(c.name, releasename.Hints{}), lib)
		var got int64
		if m.Title != nil {
			got = m.Title.ID
		}
		if got != c.want {
			t.Errorf("%s: matched %d, want %d (%s)", c.name, got, c.want, m.Detail)
		}
	}
}

func TestLanguageWordInMovieTitleWrongYear1313(t *testing.T) {
	lib := []TitleRef{{ID: 1, Name: "The Italian Job", Year: 2003}}
	m := MatchTitle(releasename.Parse("The.Italian.Job.2010.1080p.BluRay-GRP", releasename.Hints{}), lib)
	if m.Title != nil {
		t.Errorf("another year matched: %s", m.Detail)
	}
}
