package discover

import (
	"context"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestWithYearMoviesYearFirst(t *testing.T) {
	mv := func(id string, y int) metadata.Movie {
		return metadata.Movie{Name: "m" + id, Year: y, IDs: map[string]string{"tmdb": id}}
	}
	find := func(_ context.Context, name string, year int) ([]metadata.Movie, error) {
		if name != "Strike" || year != 2017 {
			t.Fatalf("asked %q %d", name, year)
		}
		return []metadata.Movie{mv("2", 2001), mv("3", 2017), mv("1", 1999)}, nil
	}
	got := WithYearMovies(context.Background(), find, "Strike 2017", 0, []metadata.Movie{mv("1", 1999)})
	ids := ""
	for _, m := range got {
		ids += m.IDs["tmdb"]
	}
	if ids != "312" {
		t.Fatalf("order = %s, want 312", ids)
	}
	if n := len(WithYearMovies(context.Background(), find, "Strike", 0, nil)); n != 0 {
		t.Fatalf("no year: %d", n)
	}
}

func TestIDOrYearText(t *testing.T) {
	for _, c := range []struct {
		name string
		year int
		q    string
		byID bool
		want float64
	}{
		{"Strike", 2017, "Strike 2017", false, 1},                  // the year is the year
		{"Strike", 2010, "Strike 2017", false, 0.8},                // another year: a step lower
		{"Blade Runner 2049", 2017, "Blade Runner 2049", false, 1}, // a year in the title still matches fully
		{"Other Film", 1990, "tmdb:72748", true, 1},                // an id is a full match
		{"Strike Back", 2010, "Strike", false, 1},                  // no year: as before
		{"Lucky", 2017, "Strike 2017", false, 0.3},                 // a row the source matched another way
	} {
		if got := idOrYearText(c.byID, c.name, c.year, c.q); got < c.want-1e-9 || got > c.want+1e-9 {
			t.Errorf("%q %d for %q = %v, want %v", c.name, c.year, c.q, got, c.want)
		}
	}
}
