package sources

import (
	"context"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const (
	packBoth = "Copper.Valley.S01-S02.1080p.WEB-DL.H.264-QUILL"
	packOne  = "Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL"
)

// seasonOneAfterTaken searches season 1 while season 2's search takes the
// Slots named in taken, after season 1's search has read them as wanted.
func seasonOneAfterTaken(t *testing.T, taken ...string) (showFix, *domain.Job, []int64) {
	t.Helper()
	var f showFix
	ts := &tvServer{answer: func(url.Values) []string {
		for _, l := range taken {
			exec(t, f.fixture, "UPDATE slots SET state = 'downloading' WHERE id = ?", f.slots[l])
		}
		return []string{packOne, packBoth + "|6000"}
	}}
	f = threeSeasonShow(t, ts.start(t))
	var grabs []int64
	sr := &Searcher{Store: f.s, OnChosen: func(_ context.Context, _, releaseID int64) { grabs = append(grabs, releaseID) }}
	j := runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID})
	if j.State != "done" {
		t.Fatalf("job %s %+v", j.State, j.Error)
	}
	return f, &j, grabs
}

// Season 2 took the best pack first: season 1 takes the next passing pack.
func TestHandleSeason_PackTakenPicksNext(t *testing.T) {
	f, j, grabs := seasonOneAfterTaken(t, "S02E01", "S02E02")
	both, one := relByName(t, f.fixture, packBoth), relByName(t, f.fixture, packOne)
	if both.State != "passed_over" || one.State != "chosen" {
		t.Fatalf("two-season pack %s, season 1 pack %s", both.State, one.State)
	}
	if !slices.Equal(grabs, []int64{one.ID}) {
		t.Fatalf("grabs %v, want only %d", grabs, one.ID)
	}
	if id, _ := j.Result["chosen_release_id"].(float64); int64(id) != one.ID {
		t.Fatalf("job result %+v, want chosen_release_id %d", j.Result, one.ID)
	}
	for _, l := range []string{"S01E01", "S01E02", "S01E03"} {
		if st := f.state(t, l); st != mediafiles.SlotChosen {
			t.Fatalf("%s is %s", l, st)
		}
	}
	for _, l := range []string{"S02E01", "S02E02"} {
		if st := f.state(t, l); st != mediafiles.SlotDownloading {
			t.Fatalf("%s is %s", l, st)
		}
	}
}

// The taken pack fills season 1 as well: nothing more is grabbed.
func TestHandleSeason_PackTakenForBothSeasonsGrabsNothing(t *testing.T) {
	f, _, grabs := seasonOneAfterTaken(t, "S01E01", "S01E02", "S01E03", "S02E01", "S02E02")
	if len(grabs) != 0 {
		t.Fatalf("grabs %v", grabs)
	}
	if st := f.state(t, "S01E01"); st != mediafiles.SlotDownloading {
		t.Fatalf("S01E01 is %s", st)
	}
}

// One season 1 episode was taken: the packs holding it are skipped, and only
// the episodes still looking are searched on their own.
func TestHandleSeason_EpisodeTakenQueuesOnlyTheRest(t *testing.T) {
	f, j, grabs := seasonOneAfterTaken(t, "S01E02")
	if len(grabs) != 0 {
		t.Fatalf("grabs %v", grabs)
	}
	if n, _ := j.Result["episodes_queued"].(float64); n != 2 {
		t.Fatalf("episodes queued %v, want 2", j.Result["episodes_queued"])
	}
	if st := f.state(t, "S01E02"); st != mediafiles.SlotDownloading {
		t.Fatalf("S01E02 is %s", st)
	}
}

// A feed check that loses the two-season pack takes the season 1 pack.
func TestFeedCheck_PackTakenPicksNext(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(packOne, time.Now().Add(-2*time.Hour), 50, ""), item(packBoth, time.Now().Add(-2*time.Hour), 6000, "")))
	f := threeSeasonShow(t, lf.url(t))
	feedOn(t, f.fixture)
	var grabs []int64
	sr := &Searcher{Store: f.s, OnChosen: func(_ context.Context, _, rel int64) { grabs = append(grabs, rel) }}
	beforeSettle = func(int64) {
		exec(t, f.fixture, "UPDATE slots SET state = 'downloading' WHERE id IN (?, ?)", f.slots["S02E01"], f.slots["S02E02"])
	}
	t.Cleanup(func() { beforeSettle = nil })
	if j := runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil); j.State != "done" {
		t.Fatalf("feed job %s %+v", j.State, j.Error)
	}
	one := relByName(t, f.fixture, packOne)
	if one.State != "chosen" || !slices.Equal(grabs, []int64{one.ID}) {
		t.Fatalf("season 1 pack %s, grabs %v", one.State, grabs)
	}
	if st := f.state(t, "S01E01"); st != mediafiles.SlotChosen {
		t.Fatalf("S01E01 is %s", st)
	}
}

// An album search whose track was taken meanwhile grabs no other album
// release over it.
func TestHandleAlbum_TrackTakenGrabsNothing(t *testing.T) {
	ms := &musicServer{answer: func(url.Values) []string {
		return []string{mp3, flac, "Velvet Cartography - Low Tide Atlas (2019) [FLAC] [CD]#3"}
	}}
	f := seedArtist(t, ms.start(t))
	var grabs []int64
	sr := &Searcher{Store: f.s, OnChosen: func(_ context.Context, _, rel int64) { grabs = append(grabs, rel) }}
	beforeSettle = func(int64) {
		exec(t, f.fixture, "UPDATE slots SET state = 'downloading' WHERE id = ?", f.slots["Low Tide Atlas 1-2"])
	}
	t.Cleanup(func() { beforeSettle = nil })
	if j := f.albumJob(t, sr, lta, nil); j.State != "done" {
		t.Fatalf("album job %s %+v", j.State, j.Error)
	}
	if len(grabs) != 0 || f.state(t, "Low Tide Atlas 1-1") != mediafiles.SlotWanted {
		t.Fatalf("grabs %v, 1-1 %s", grabs, f.state(t, "Low Tide Atlas 1-1"))
	}
}
