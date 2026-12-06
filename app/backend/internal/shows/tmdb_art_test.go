package shows

import (
	"context"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// findingShows is a TMDB source that also answers TMDB's find, as the
// app's own TMDB source does.
type findingShows struct {
	*fakeShows
	find  map[string][2]string // "tvdb:200" -> tmdb id, wide picture
	calls *int
}

func (f findingShows) ShowTMDBMatch(_ context.Context, id string) (string, string, error) {
	if f.calls != nil {
		*f.calls++
	}
	if v, ok := f.find[id]; ok {
		return v[0], v[1], nil
	}
	return "", "", metadata.ErrShowNotFound
}

func storedArt(t *testing.T, svc *Service, id int64) (tmdb, backdrop string) {
	t.Helper()
	_ = svc.Store.Read().QueryRowContext(context.Background(),
		"SELECT COALESCE(json_extract(source_ids, '$.tmdb'), ''), COALESCE(backdrop, '') FROM titles WHERE id = ?", id).Scan(&tmdb, &backdrop)
	return
}

// A show added and refreshed from TVmaze gets TMDB's id and wide picture,
// so its library card is the wide art and not a cut poster (#1174).
func TestTVmazeShowGetsTMDBArt(t *testing.T) {
	s := open(t)
	maze := &fakeShows{}
	maze.set(labShow("tvmaze", "300"), "tvmaze:300", "tvdb:200", "imdb:tt0100")
	calls := 0
	tmdb := findingShows{fakeShows: &fakeShows{}, find: map[string][2]string{"tvdb:200": {"100", "https://img/w1280/wide.jpg"}}, calls: &calls}
	svc := New(&library.Service{Store: s, Queue: jobs.New(s, jobs.Options{}), Shows: metadata.ShowSources{"tmdb": tmdb, "tvmaze": maze, "tvdb": &fakeShows{err: metadata.ErrNoTVDBKey}},
		Now: func() time.Time { return now }})
	addShowFolder(t, s)
	ctx := context.Background()
	id, _, err := svc.AddShow(ctx, "tvmaze:300", ShowAddOptions{Source: "tvmaze"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if tm, bd := storedArt(t, svc, id); tm != "100" || bd != "https://img/w1280/wide.jpg" {
		t.Fatalf("after add: tmdb %q backdrop %q", tm, bd)
	}
	// TVmaze gives no wide picture on refresh either: it is kept, not wiped,
	// and TMDB is not asked again for it.
	before := calls
	if _, err := svc.RefreshShow(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	if tm, bd := storedArt(t, svc, id); tm != "100" || bd != "https://img/w1280/wide.jpg" {
		t.Fatalf("after refresh: tmdb %q backdrop %q", tm, bd)
	}
	if calls != before {
		t.Fatalf("refresh asked TMDB's find %d more times", calls-before)
	}
}

// A TMDB id copied from the TVDB id that TMDB does not confirm as the same
// show is not put back by the find: the find names another show.
func TestTVmazeShowRefusedCopiedTMDBStaysEmpty(t *testing.T) {
	s := open(t)
	maze := &fakeShows{}
	maze.set(mazeChef("82817"), "tvmaze:7201", "tvdb:82817")
	tmdb := findingShows{fakeShows: &fakeShows{}, find: map[string][2]string{"tvdb:82817": {"82817", "https://img/w1280/squid.jpg"}}}
	svc := New(&library.Service{Store: s, Queue: jobs.New(s, jobs.Options{}), Shows: metadata.ShowSources{"tmdb": tmdb, "tvmaze": maze, "tvdb": &fakeShows{err: metadata.ErrNoTVDBKey}},
		Now: func() time.Time { return now }})
	addShowFolder(t, s)
	id, _, err := svc.AddShow(context.Background(), "tvmaze:7201", ShowAddOptions{Source: "tvmaze"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if tm, bd := storedArt(t, svc, id); tm != "" || bd != "" {
		t.Fatalf("tmdb %q backdrop %q", tm, bd)
	}
}

// A show TMDB does not know is stored as before: no TMDB id, no picture.
func TestTVmazeShowTMDBMissKeepsPoster(t *testing.T) {
	s := open(t)
	maze := &fakeShows{}
	maze.set(labShow("tvmaze", "300"), "tvmaze:300", "tvdb:200", "imdb:tt0100")
	tmdb := findingShows{fakeShows: &fakeShows{}}
	svc := New(&library.Service{Store: s, Queue: jobs.New(s, jobs.Options{}), Shows: metadata.ShowSources{"tmdb": tmdb, "tvmaze": maze, "tvdb": &fakeShows{err: metadata.ErrNoTVDBKey}},
		Now: func() time.Time { return now }})
	addShowFolder(t, s)
	id, _, err := svc.AddShow(context.Background(), "tvmaze:300", ShowAddOptions{Source: "tvmaze"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if tm, bd := storedArt(t, svc, id); tm != "" || bd != "" {
		t.Fatalf("tmdb %q backdrop %q", tm, bd)
	}
}
