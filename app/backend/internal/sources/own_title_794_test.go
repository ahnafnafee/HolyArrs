package sources

import (
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Indexers are asked for the source's name; the user's own title
// only joins as another name.
func TestOwnTitleSearchesSourceName(t *testing.T) {
	own := "Dom z papieru"
	ti := mediafiles.Title{Name: own, CustomName: &own, ProviderName: "Money Heist", Aliases: []string{"La Casa de Papel"}}
	q := showQuery(ti, 1, nil)
	if q.Title != "Money Heist" || !slices.Contains(q.Aliases, own) || !slices.Contains(q.Aliases, "La Casa de Papel") {
		t.Fatalf("query %q aliases %v", q.Title, q.Aliases)
	}
}
