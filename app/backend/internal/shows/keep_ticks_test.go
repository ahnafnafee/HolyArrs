package shows

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// tickShow adds the fake show (two seasons, two episodes each) and answers
// helpers to read and change its ticks.
func tickShow(t *testing.T) (svc *Service, s *database.Store, id int64, seasonOn func(int) bool, showOn func() (bool, string), tick func(string, bool)) {
	t.Helper()
	svc, s, _, _ = addShowService(t)
	ctx := context.Background()
	addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	seasonOn = func(n int) bool {
		t.Helper()
		ss, err := Seasons(ctx, s.Read(), id, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range ss {
			if x.Number == n {
				return x.KeepUpToDate
			}
		}
		t.Fatalf("no season %d", n)
		return false
	}
	showOn = func() (bool, string) {
		t.Helper()
		var on bool
		var policy string
		if err := s.Read().QueryRow("SELECT keep_up_to_date, new_parts_policy FROM titles WHERE id = ?", id).Scan(&on, &policy); err != nil {
			t.Fatal(err)
		}
		return on, policy
	}
	tick = func(ep string, keep bool) {
		t.Helper()
		if _, err := svc.TickEpisode(ctx, episodes(t, s, id)[ep].ItemID, keep, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	return
}

// A show switched off with old ticks: ticking one episode keeps only that
// one, so the old ticks do not start downloading (#1431).
func TestTickOnOffShowKeepsOnlyThatEpisode(t *testing.T) {
	_, s, id, seasonOn, showOn, tick := tickShow(t)
	execT(t, s, "UPDATE titles SET keep_up_to_date = 0, new_parts_policy = 'all' WHERE id = ?", id)
	tick("S02E01", true)
	eps := episodes(t, s, id)
	if on, policy := showOn(); !on || policy != "none" {
		t.Fatalf("show on %v, new seasons %q; want on, none", on, policy)
	}
	if !eps["S02E01"].Keep || eps["S02E02"].Keep || eps["S01E01"].Keep || eps["S01E02"].Keep {
		t.Fatalf("old ticks survived: %+v", eps)
	}
	if seasonOn(1) || !seasonOn(2) {
		t.Fatalf("season 1 on %v, season 2 on %v; want off, on", seasonOn(1), seasonOn(2))
	}
}

// Unticking on a show that is off changes nothing else: nothing wakes up.
func TestUntickOnOffShowStaysOff(t *testing.T) {
	_, s, id, _, showOn, tick := tickShow(t)
	execT(t, s, "UPDATE titles SET keep_up_to_date = 0 WHERE id = ?", id)
	tick("S01E01", false)
	if on, _ := showOn(); on {
		t.Fatal("unticking switched the show on")
	}
	if !episodes(t, s, id)["S01E02"].Keep {
		t.Fatal("unticking one episode changed another")
	}
}

// A kept show: ticking in a season that is off turns that season on with
// only that episode, clearing its leftover ticks; unticking the last one
// turns the season off and, with no new seasons wanted, the show too.
func TestTickSeasonFollowsAndShowSleeps(t *testing.T) {
	svc, s, id, seasonOn, showOn, tick := tickShow(t)
	ctx := context.Background()
	execT(t, s, "UPDATE titles SET new_parts_policy = 'none' WHERE id = ?", id)
	if err := svc.TickSeason(ctx, id, 2, false, domain.System); err != nil {
		t.Fatal(err)
	}
	// A leftover tick in season 2 while the season is off.
	execT(t, s, "UPDATE items SET keep_up_to_date = 1 WHERE id = ?", episodes(t, s, id)["S02E02"].ItemID)
	tick("S02E01", true)
	if eps := episodes(t, s, id); !seasonOn(2) || !eps["S02E01"].Keep || eps["S02E02"].Keep {
		t.Fatalf("season 2 on %v, episodes %+v; want on with only S02E01", seasonOn(2), eps)
	}
	tick("S02E01", false)
	if seasonOn(2) {
		t.Fatal("season 2 stayed on with nothing kept")
	}
	if on, _ := showOn(); !on {
		t.Fatal("show went off while season 1 is kept")
	}
	if err := svc.TickSeason(ctx, id, 1, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if on, _ := showOn(); on {
		t.Fatal("show stayed on with nothing kept and no new seasons wanted")
	}
}

// A show that waits for new seasons stays on with nothing ticked, so a
// tick and an untick do not lose "new seasons" (#1431).
func TestFutureShowKeepsNewSeasons(t *testing.T) {
	svc, s, id, _, showOn, tick := tickShow(t)
	ctx := context.Background()
	execT(t, s, "UPDATE titles SET new_parts_policy = 'all' WHERE id = ?", id)
	for _, n := range []int{1, 2} {
		if err := svc.TickSeason(ctx, id, n, false, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	tick("S01E01", true)
	tick("S01E01", false)
	if on, policy := showOn(); !on || policy != "all" {
		t.Fatalf("show on %v, new seasons %q; want on, all", on, policy)
	}
}

func execT(t *testing.T, s *database.Store, q string, args ...any) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
		t.Fatal(err)
	}
}
