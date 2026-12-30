package importer

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// NameImports asks Plan, for a release the Source's id put on the movie.
func TestNameImports(t *testing.T) {
	year := 1982
	ti := mediafiles.Title{ID: 1, Kind: "movie", Name: "The Thing", Year: &year, Aliases: []string{"La Cosa"}}
	others := []mediafiles.TitleRef{{ID: 2, Name: "Das Ding", Year: 1982}}
	for name, want := range map[string]bool{
		"The.Thing.1982.1080p.BluRay-GRP":              true,
		"La Cosa (1982) 1080p BluRay-GRP":              true,
		"Нечто.1982.RUS.1080p.BluRay-GRP":              true,
		"La.Chose.1982.FRENCH.1080p.BluRay-GRP":        true,
		"La.Chose.1982.MULTi.1080p.BluRay-GRP":         true,
		"La.Chose.1983.FRENCH.1080p.BluRay-GRP":        false,
		"La.Chose.FRENCH.1080p.BluRay-GRP":             false,
		"La.Chose.1982.1080p.BluRay-GRP":               false,
		"Das.Ding.1982.GERMAN.1080p.BluRay-GRP":        false, // another movie of the library
		"Das Ding / Irgendwas (1982) GERMAN 1080p-GRP": false, // the same, as one of two names
		"The.Thing.Called.Love.1982.FRENCH.1080p-GRP":  false,
		"RiffTrax The Thing 1080p WEB-DL-GRP":          false,
		"The.Thing.Called.Love.1993.1080p-GRP":         false,
		"1080p.BluRay-GRP":                             false,
		"":                                             false,
	} {
		if got := NameImports(name, 4<<30, ti, others); got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
}
