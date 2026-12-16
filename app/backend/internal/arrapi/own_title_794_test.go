package arrapi

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Other apps get the source's name as the clean title, not the user's own
// title.
func TestOwnTitleCleanTitleIsSourceName(t *testing.T) {
	own := "Ojciec chrzestny"
	var m movie
	movieDetails(&m, mediafiles.Title{Name: own, CustomName: &own, ProviderName: "The Godfather"})
	if m.CleanTitle != "thegodfather" || m.OriginalTitle != "The Godfather" {
		t.Fatalf("clean %q original %q", m.CleanTitle, m.OriginalTitle)
	}
}
