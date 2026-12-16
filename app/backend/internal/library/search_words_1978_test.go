package library

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// #1978: saved search words are other names of the title, survive a refresh,
// and stop being names once removed.
func TestSearchWordsSavedKeptRemoved(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	addFolder(t, s)
	m := metadata.Movie{Name: "Kleks Academy 2", Year: 2025, IDs: map[string]string{"tmdb": "1"}, CinemaDate: d("2025-01-01")}
	provider := metadata.Static{Movies: []metadata.Movie{m}}
	svc := &Service{Store: s, Metadata: &provider, Now: func() time.Time { return now }}
	id, err := AddMovie(ctx, s, m, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	words := []string{"  Akademia  Pana Kleksa 2 ", "", "akademia pana kleksa 2"}
	if _, err := svc.Edit(ctx, id, TitleChange{SearchWords: &words}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RefreshTitle(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	ti := titleBy(t, s, id)
	if !slices.Equal(ti.SearchWords, []string{"Akademia Pana Kleksa 2"}) || !slices.Contains(ti.Aliases, "Akademia Pana Kleksa 2") {
		t.Fatalf("saved: words %q aliases %q", ti.SearchWords, ti.Aliases)
	}
	none := []string{}
	if _, err := svc.Edit(ctx, id, TitleChange{SearchWords: &none}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	ti = titleBy(t, s, id)
	if len(ti.SearchWords) != 0 || slices.Contains(ti.Aliases, "Akademia Pana Kleksa 2") {
		t.Fatalf("removed: words %q aliases %q", ti.SearchWords, ti.Aliases)
	}
	for _, bad := range [][]string{{"ab"}, {"one one", "two two", "three three", "four four"}} {
		if _, err := svc.Edit(ctx, id, TitleChange{SearchWords: &bad}, false, domain.System); !errors.Is(err, ErrBadSearchWords) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
}
