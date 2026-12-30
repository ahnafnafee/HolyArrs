package shows

import (
	"context"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// officeOld is the end of The Office season 4 as TheTVDB lists it: the last
// episode is two.
var officeOld = []library.OldEpisode{
	{Season: 4, Number: 13, AirDate: "2008-05-01", Title: "Night Out"},
	{Season: 4, Number: 14, AirDate: "2008-05-08", Title: "Goodbye, Toby (1)"},
	{Season: 4, Number: 15, AirDate: "2008-05-08", Title: "Goodbye, Toby (2)"},
	{Season: 5, Number: 1, AirDate: "2008-09-25", Title: "Weight Loss"},
}

func officeShow(doubleAt int) metadata.Show {
	sh := metadata.Show{Source: "tmdb", Name: "The Office", Year: 2005, Status: "ended", IDs: map[string]string{"tmdb": "2316"},
		Seasons: []metadata.Season{{Number: 4, Name: "Season 4"}, {Number: 5, Name: "Season 5"}}}
	day := func(s string) *time.Time { return d(s) }
	sh.Episodes = []metadata.Episode{
		{Season: 4, Number: 13, Name: "Night Out", ID: "o413", AirDate: day("2008-05-01"), AirDay: "2008-05-01"},
		{Season: 4, Number: doubleAt, Name: "Goodbye Toby", ID: "o414", AirDate: day("2008-05-08"), AirDay: "2008-05-08"},
		{Season: 5, Number: 1, Name: "Weight Loss", ID: "o501", AirDate: day("2008-09-25"), AirDay: "2008-09-25"},
	}
	return sh
}

func aliasesOf(t *testing.T, s *database.Store, titleID int64) map[string]mediafiles.EpisodeAlias {
	t.Helper()
	its, err := database.Select[mediafiles.Item](context.Background(), s.Read(), "items", "title_id = ? AND kind = 'episode'", titleID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]mediafiles.EpisodeAlias{}
	for _, it := range its {
		out[key(*it.Numbers.Season, *it.Numbers.Episode)] = it.Numbers.OtherNumber()
	}
	return out
}

// The alias is written, a second move leaves it, and a refresh keeps it, also
// when the source renumbers the episode. A later move's list replaces it, and
// Change match lets it go: the numbers were the other show's.
func TestEpisodeAliasLife(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	src := &fakeShows{}
	sh := officeShow(14)
	src.set(sh, "tmdb:2316")
	ti := seedShow(t, s, sh, library.SeasonsAll)
	svc := showService(s, metadata.ShowSources{"tmdb": src})
	want := mediafiles.EpisodeAlias{Season: 4, Episode: 14, Through: 15}
	none := mediafiles.EpisodeAlias{}

	for _, run := range []string{"first", "second"} {
		rep, err := svc.SetEpisodeAliases(ctx, ti.ID, officeOld, domain.System)
		if err != nil || rep.Aliased != 1 {
			t.Fatalf("%s: %+v %v", run, rep, err)
		}
		if got := aliasesOf(t, s, ti.ID); got["S04E14"] != want || got["S04E13"] != none || got["S05E01"] != none {
			t.Fatalf("%s: %+v", run, got)
		}
	}
	for _, at := range []int{14, 15} {
		src.set(officeShow(at), "tmdb:2316")
		if _, err := svc.RefreshShow(ctx, ti.ID, domain.System, nil); err != nil {
			t.Fatal(err)
		}
	}
	if got := aliasesOf(t, s, ti.ID); got["S04E13"] != none || got["S05E01"] != none {
		t.Fatalf("a refresh gave aliases to others: %+v", got)
	}
	src.set(officeShow(14), "tmdb:2316")
	if _, err := svc.RefreshShow(ctx, ti.ID, domain.System, nil); err != nil {
		t.Fatal(err)
	}

	moved := append([]library.OldEpisode{}, officeOld[:1]...)
	moved = append(moved, library.OldEpisode{Season: 9, Number: 3, AirDate: "2008-09-25", Title: "Weight Loss"})
	if _, err := svc.SetEpisodeAliases(ctx, ti.ID, moved, domain.System); err != nil {
		t.Fatal(err)
	}
	if got := aliasesOf(t, s, ti.ID); got["S04E14"] != none || got["S05E01"] != (mediafiles.EpisodeAlias{Season: 9, Episode: 3}) {
		t.Fatalf("a newer list left old aliases: %+v", got)
	}

	other := officeShow(14)
	other.IDs = map[string]string{"tmdb": "999"}
	src.set(other, "tmdb:999")
	if err := svc.Service.ChangeMatch(ctx, ti.ID, "tmdb:999", domain.System); err != nil {
		t.Fatal(err)
	}
	if n := aliasesOf(t, s, ti.ID); n["S05E01"] != none {
		t.Fatalf("Change match kept the old show's numbers: %+v", n)
	}
}
