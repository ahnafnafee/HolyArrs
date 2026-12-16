package sources

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// feedSoonRun posts S02E02 to the feed now, with the episode airing in
// airIn, runs one feed check and returns the episode Slot's state.
func feedSoonRun(t *testing.T, airIn time.Duration) mediafiles.SlotState {
	t.Helper()
	lf := &liveFeed{}
	lf.set(feedOf(item("Copper Valley S02E02 1080p WEB h264-EDITH", time.Now().Add(-time.Minute), 50, "")))
	f := seedShow(t, lf.url(t), nil)
	air := time.Now().UTC().Add(airIn)
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE items SET air_date = ?, air_day = ?, air_timed = 1 WHERE id = ?",
			database.FormatTime(air), air.Format(time.DateOnly), f.items["S02E02"])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	j := runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindFeedCheck, nil, nil)
	if j.State != "done" {
		t.Fatalf("feed job %s %v", j.State, j.Error)
	}
	var st string
	_ = f.s.Read().QueryRow("SELECT state FROM slots WHERE id = ?", f.slots["S02E02"]).Scan(&st)
	return mediafiles.SlotState(st)
}

// A release posted a few hours before its episode airs (within the
// early-release grace) is taken from the feed as it is posted (#1026).
func TestFeed_TakesEarlyPostWithinGrace(t *testing.T) {
	if st := feedSoonRun(t, 6*time.Hour); st != mediafiles.SlotChosen {
		t.Fatalf("S02E02 airing in 6 hours: %s, want chosen", st)
	}
}

// One posted days before the air time is still left alone.
func TestFeed_LeavesPostLongBeforeAirTime(t *testing.T) {
	if st := feedSoonRun(t, 72*time.Hour); st != mediafiles.SlotNotOutYet {
		t.Fatalf("S02E02 airing in 3 days: %s, want not_out_yet", st)
	}
}
