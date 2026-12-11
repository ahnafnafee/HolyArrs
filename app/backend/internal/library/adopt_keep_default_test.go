package library

import (
	"context"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// adoptDune brings the Dune folder in with the choice c and returns its title
// and Main Version.
func adoptDune(t *testing.T, s *database.Store, c AdoptChoice) (mediafiles.Title, mediafiles.Version) {
	t.Helper()
	ctx := context.Background()
	lf := addFolder(t, s)
	adoptTree(t, lf.Path)
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{c}, domain.System)
	if err != nil || len(res) != 1 || res[0].Error != "" || res[0].TitleID == 0 {
		t.Fatalf("adopt %+v %v", res, err)
	}
	var title mediafiles.Title
	if err := database.Get(ctx, s.Read(), "titles", res[0].TitleID, &title); err != nil {
		t.Fatal(err)
	}
	vs, err := database.Select[mediafiles.Version](ctx, s.Read(), "versions", "title_id = ?", title.ID)
	if err != nil || len(vs) != 1 {
		t.Fatalf("versions %+v %v", vs, err)
	}
	return title, vs[0]
}

var duneChoice = AdoptChoice{Folder: "Dune - Part Two (2024)", TMDB: "693134"}

// A movie brought in from files already on disk follows the saved Movies
// Keep up to date default, as one added by hand does.
func TestAdoptUsesTheSavedMovieKeepDefault(t *testing.T) {
	s := open(t)
	if err := SetTitleDefaults(context.Background(), s, TitleDefaults{}, []string{"movie_keep_up_to_date"}, domain.System); err != nil {
		t.Fatal(err)
	}
	title, v := adoptDune(t, s, duneChoice)
	if title.KeepUpToDate || v.KeepUpToDate {
		t.Fatalf("saved off: title %v version %v", title.KeepUpToDate, v.KeepUpToDate)
	}
}

// With nothing saved, and with only the Shows default saved off, an adopted
// movie is kept up to date as before.
func TestAdoptKeepsUpToDateWithoutASavedMovieDefault(t *testing.T) {
	for name, keys := range map[string][]string{"nothing saved": nil, "only the Shows default": {"show_keep_up_to_date"}} {
		t.Run(name, func(t *testing.T) {
			s := open(t)
			if keys != nil {
				if err := SetTitleDefaults(context.Background(), s, TitleDefaults{}, keys, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			title, v := adoptDune(t, s, duneChoice)
			if !title.KeepUpToDate || !v.KeepUpToDate {
				t.Fatalf("title %v version %v", title.KeepUpToDate, v.KeepUpToDate)
			}
		})
	}
}

// A movie the move from Radarr brings keeps what the move sets: the saved
// Movies default is left out.
func TestAdoptFromMoveLeavesTheSavedMovieKeepDefaultOut(t *testing.T) {
	s := open(t)
	if err := SetTitleDefaults(context.Background(), s, TitleDefaults{}, []string{"movie_keep_up_to_date"}, domain.System); err != nil {
		t.Fatal(err)
	}
	c := duneChoice
	c.FromMove = true
	title, v := adoptDune(t, s, c)
	if !title.KeepUpToDate || !v.KeepUpToDate {
		t.Fatalf("title %v version %v", title.KeepUpToDate, v.KeepUpToDate)
	}
}

func TestSavedKeep(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if k, err := SavedKeep(ctx, s.Read(), "movie"); err != nil || k != nil {
		t.Fatalf("nothing saved: %v %v", k, err)
	}
	if err := SetTitleDefaults(ctx, s, TitleDefaults{Show: KindDefaults{KeepUpToDate: true}}, []string{"movie_keep_up_to_date", "show_keep_up_to_date"}, domain.System); err != nil {
		t.Fatal(err)
	}
	if k, err := SavedKeep(ctx, s.Read(), "movie"); err != nil || k == nil || *k {
		t.Fatalf("movie saved off: %v %v", k, err)
	}
	if k, err := SavedKeep(ctx, s.Read(), "show"); err != nil || k == nil || !*k {
		t.Fatalf("show saved on: %v %v", k, err)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if k, err := SavedKeep(gone, s.Read(), "movie"); err == nil || k != nil {
		t.Fatalf("a read that failed: %v %v", k, err)
	}
}

// AdoptKeep leaves the saved default out for a folder the move brings and
// for the "Episodes I have" choice; any other folder takes it.
func TestAdoptKeep(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if err := SetTitleDefaults(ctx, s, TitleDefaults{}, []string{"show_keep_up_to_date"}, domain.System); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]AdoptChoice{"move": {FromMove: true}, "episodes I have": {Seasons: SeasonsHave}} {
		if k, err := AdoptKeep(ctx, s.Read(), "show", c); err != nil || k != nil {
			t.Fatalf("%s: %v %v", name, k, err)
		}
	}
	for name, c := range map[string]AdoptChoice{"no choice": {}, "future": {Seasons: SeasonsFuture}} {
		if k, err := AdoptKeep(ctx, s.Read(), "show", c); err != nil || k == nil || *k {
			t.Fatalf("%s: %v %v", name, k, err)
		}
	}
}
