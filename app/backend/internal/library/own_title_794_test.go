package library

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A user's own title survives a refresh, and an empty one brings the
// source's name back; the source's name is kept all along.
func TestOwnTitleKeptByRefreshAndReset(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	addFolder(t, s)
	m := metadata.Movie{Name: "The Godfather", Year: 1972, IDs: map[string]string{"tmdb": "238"}, CinemaDate: d("1972-03-14")}
	provider := metadata.Static{Movies: []metadata.Movie{m}}
	svc := &Service{Store: s, Metadata: &provider, Now: func() time.Time { return now }}
	id, err := AddMovie(ctx, s, m, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	own := "  Ojciec chrzestny "
	if _, err := svc.Edit(ctx, id, TitleChange{CustomName: &own}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RefreshTitle(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	ti := titleBy(t, s, id)
	if ti.Name != "Ojciec chrzestny" || ti.CustomName == nil || ti.ProviderName != "The Godfather" || ti.SortName != SortName("Ojciec chrzestny") {
		t.Fatalf("after refresh: name %q custom %v provider %q sort %q", ti.Name, ti.CustomName, ti.ProviderName, ti.SortName)
	}
	empty := ""
	if _, err := svc.Edit(ctx, id, TitleChange{CustomName: &empty}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	ti = titleBy(t, s, id)
	if ti.Name != "The Godfather" || ti.CustomName != nil || ti.SortName != "godfather" {
		t.Fatalf("after reset: name %q custom %v sort %q", ti.Name, ti.CustomName, ti.SortName)
	}
	bad := "two\nlines"
	if _, err := svc.Edit(ctx, id, TitleChange{CustomName: &bad}, false, domain.System); !errors.Is(err, ErrBadCustomName) {
		t.Fatalf("control characters: %v", err)
	}
}
