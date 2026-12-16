package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// #1828: a Spanish site file names the show, then tag brackets, then
// "[Cap.SEE]"; it must match the show, numbers in the show's name or not.
func TestIssue1828CapFileMatchesShow(t *testing.T) {
	shows := []TitleRef{
		{ID: 1, Name: "Los testamentos", Year: 2025, Kind: "show"},
		{ID: 2, Name: "9-1-1", Year: 2018, Kind: "show"},
		{ID: 3, Name: "Los 100", Year: 2014, Kind: "show"},
	}
	for name, want := range map[string]int64{
		"Los testamentos [HDTV 720p][Cap.110].mkv":                        1,
		"Los testamentos - Temporada 1 [HDTV 720p][Cap.101][AC3 5.1].mkv": 1,
		"9-1-1 [HDTV 720p][Cap.203].mkv":                                  2,
		"Los 100 [HDTV 1080p][Cap.301](website.com).mkv":                  3,
	} {
		m := MatchTitle(releasename.Parse(name, releasename.Hints{Show: true}), shows)
		if m.Title == nil || m.Title.ID != want {
			t.Errorf("%q matched %+v, want show %d", name, m.Title, want)
		}
	}
}
