package mediafiles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// Releases named with a translated title match once the Title holds that name.
func TestMatchTitleTranslatedNames(t *testing.T) {
	lib := []TitleRef{
		{ID: 1, Kind: "movie", Name: "Puss in Boots", Year: 2011, Aliases: []string{"Il gatto con gli stivali"}},
		{ID: 2, Kind: "show", Name: "Percy Jackson and the Olympians", Aliases: []string{"Percy Jackson e gli dei dell'Olimpo", "Percy Jackson"}},
	}
	cases := []struct {
		rel  string
		show bool
		id   int64
	}{
		{"Il.gatto.con.gli.stivali.2011.ITA.1080p.BluRay.x264", false, 1},
		{"Percy Jackson and the Olympians Percy Jackson e gli dei dell Olimpo S03E01 La mia Operazione di Salvataggio Finisce Parecchio Male ITA ENG 2160p DSNP WEB-DL DD 5.1 H.265", true, 2},
		{"Percy Jackson and the Olympians Percy Jackson e gli dei dell Olimpo S03E01 La mia Operazione di Salvataggio Finisce Parecchio Male ITA ENG 1080p DSNP WEB-DL DD 5.1 H.264", true, 2},
	}
	for _, c := range cases {
		m := MatchTitle(releasename.Parse(c.rel, releasename.Hints{Show: c.show}), lib)
		if m.Title == nil || m.Title.ID != c.id {
			t.Errorf("%s: got %+v", c.rel, m)
		}
	}
}
