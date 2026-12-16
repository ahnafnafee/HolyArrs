package subtitles

import (
	"context"
	"slices"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Turning search off for a kind stops it for every title of that kind, even one
// with languages of its own, clears what was listed as missing, leaves the other
// kind alone and brings everything back when turned on again.
func TestKindOff_ShowsOrMovies(t *testing.T) {
	f := newFix(t)
	ctx := context.Background()
	db := f.st.Read()
	s := &Service{Store: f.st}
	by := domain.Actor{Kind: "user", ID: 1}
	wishAll(t, f, Want{Language: "es"})
	if err := SetWish(ctx, f.st, f.show, 0, 0, []Want{{Language: "fr"}}, false, by); err != nil {
		t.Fatal(err)
	}
	files := []int64{f.movieFile, f.ep1File, f.ep2File}
	look := func() {
		t.Helper()
		ids, err := s.staleFiles(ctx, 50, nil, map[int64]bool{})
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range ids {
			if _, err := s.Look(ctx, id, domain.System); err != nil {
				t.Fatal(err)
			}
		}
	}
	due := func() []int64 {
		t.Helper()
		d, err := s.dueFiles(ctx, 50)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(d)
		return d
	}
	save := func(movies, shows bool) {
		t.Helper()
		set := ReadSettings(ctx, db)
		set.SearchMovies, set.SearchShows = movies, shows
		if err := SaveSettings(ctx, f.st, set, by); err != nil {
			t.Fatal(err)
		}
	}
	all := slices.Sorted(slices.Values(files))

	if set := ReadSettings(ctx, db); !set.SearchMovies || !set.SearchShows {
		t.Fatalf("both are on until changed: %+v", set)
	}
	look()
	if d := due(); !slices.Equal(d, all) {
		t.Fatalf("on: due %v, want %v", d, all)
	}

	save(true, false)
	if r, _ := WishFor(ctx, db, f.show, f.showVer, f.ep1); r.From != FromOff || len(r.Wants) != 0 {
		t.Fatalf("show with its own wish: %+v", r)
	}
	if r, _ := WishFor(ctx, db, f.movie, f.movieVer, f.movieItem); len(r.Wants) != 1 {
		t.Fatalf("movies are left alone: %+v", r)
	}
	if d := due(); !slices.Equal(d, []int64{f.movieFile}) {
		t.Fatalf("shows off: due %v", d)
	}
	if _, total, err := MissingList(ctx, db, MissingFilter{Kind: "episode"}, 50, 0); err != nil || total != 0 {
		t.Fatalf("shows off: %d episodes still listed, %v", total, err)
	}

	save(false, true)
	look()
	if d := due(); slices.Contains(d, f.movieFile) || !slices.Contains(d, f.ep1File) {
		t.Fatalf("movies off, shows back on: due %v", d)
	}

	save(true, true)
	look()
	if d := due(); !slices.Equal(d, all) {
		t.Fatalf("on again: due %v, want %v", d, all)
	}
	if r, _ := WishFor(ctx, db, f.show, f.showVer, f.ep1); r.From != FromTitle || r.Wants[0].Language != "fr" {
		t.Fatalf("the show's own wish is kept: %+v", r)
	}
}

// A stand-in subtitle of a switched-off kind is not queued again for a better one.
func TestKindOff_StandInsRest(t *testing.T) {
	f := newFix(t)
	ctx := context.Background()
	for _, id := range []int64{f.movieFile, f.ep1File} {
		subPinExec(t, f.st, `INSERT INTO subtitles (created_at, created_by, updated_at, updated_by, file_id, language, forced, hearing_impaired, place, origin, state, made)
			VALUES ('2020-01-01T00:00:00.000Z', '{}', '2020-01-01T00:00:00.000Z', '{}', ?, 'es', 0, 0, 'beside', 'fetched', 'present', 'translated')`, id)
	}
	set := ReadSettings(ctx, f.st.Read())
	set.SearchShows = false
	if err := SaveSettings(ctx, f.st, set, domain.System); err != nil {
		t.Fatal(err)
	}
	got, err := stopgapsDue(ctx, f.st.Read(), 50)
	if err != nil || !slices.Equal(got, []int64{f.movieFile}) {
		t.Fatalf("shows off: %v %v, want only the movie", got, err)
	}
}
