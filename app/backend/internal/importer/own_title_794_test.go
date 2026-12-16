package importer

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A release named with the source's English name still finds a show the
// user gave a Polish title.
func TestOwnTitleShowMatchesSourceName(t *testing.T) {
	own := "Dom z papieru"
	ti := mediafiles.Title{Name: own, CustomName: &own, ProviderName: "Money Heist", Kind: "show"}
	ti.ID = 7
	ref := mediafiles.TitleRef{ID: ti.ID, Name: ti.Name, Aliases: OtherNames(ti), Year: 2017, Kind: "show"}
	m := mediafiles.MatchTitle(releasename.Parse("Money.Heist.S01E01.1080p.WEB-DL.H.264-GRP", releasename.Hints{}), []mediafiles.TitleRef{ref})
	if m.Title == nil || m.Title.ID != 7 {
		t.Fatalf("English release did not match the Polish-titled show: %+v", m)
	}
}
