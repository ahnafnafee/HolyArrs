package library

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// refreshDownMovies answers a search but fails every movie lookup, like a metadata
// server that is down.
type refreshDownMovies struct{ *metadata.Static }

func (refreshDownMovies) Movie(context.Context, string) (metadata.Movie, error) {
	return metadata.Movie{}, errors.New("530")
}

// A refresh that fails on every try must not drop the rest of the chain:
// "Search when added" still searches once the last try has failed.
func TestSearchOnAddRunsWhenRefreshKeepsFailing(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	addFolder(t, s)
	svc, _, searched := runQueue(t, s, refreshDownMovies{&metadata.Static{Movies: []metadata.Movie{dune}}})
	id, _, err := svc.Add(ctx, dune, AddOptions{SearchOnAdd: true}, domain.Actor{Kind: "user", ID: 1})
	if err != nil {
		t.Fatal(err)
	}
	js := waitJobs(t, s, 3)
	if js[0].Kind != KindRefreshTitle || js[0].State != "failed" {
		t.Fatalf("refresh job %+v", js[0])
	}
	select {
	case got := <-searched:
		if got != slotsOf(t, s, id)[0].ID {
			t.Fatalf("searched slot %d", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no search after the refresh failed")
	}
}

// An artist added with "search after" whose refresh keeps failing: earlier
// tries leave the chain alone (no repeat scans), the last try still queues
// the scan, which carries the search on.
func TestArtistChainRunsOnlyOnLastFailedRefresh(t *testing.T) {
	for _, c := range []struct {
		name     string
		attempt  int
		cancel   bool
		wantScan bool
	}{
		{"first try", 1, false, false},
		{"fourth try", 4, false, false},
		{"last try", 5, false, true},
		{"after an app restart", 6, false, true},
		{"cancelled on the last try", 5, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, s, fm, _ := musicService(t)
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			id, jobID, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{SearchAfter: true}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			fm.err = errors.New("530")
			var j domain.Job
			if err := database.Get(ctx, s.Read(), "jobs", jobID, &j); err != nil {
				t.Fatal(err)
			}
			j.Attempt, j.MaxAttempts = c.attempt, 5
			run := ctx
			if c.cancel {
				var done context.CancelFunc
				run, done = context.WithCancel(ctx)
				done()
			}
			if err := svc.handleRefreshTitle(run, &jobs.Run{Job: j}); err == nil {
				t.Fatal("refresh error was swallowed")
			}
			scans, _ := database.Select[domain.Job](ctx, s.Read(), "jobs", "dedupe_key = ?", fmt.Sprintf("%s:%d", KindScanTitle, id))
			if got := len(scans) == 1; got != c.wantScan {
				t.Fatalf("scan queued %v, want %v (%d jobs)", got, c.wantScan, len(scans))
			}
			if c.wantScan {
				then, _ := scans[0].Params["then"].([]any)
				if len(then) != 1 || then[0] != stepSearchWanted {
					t.Fatalf("scan carries %v, want the search", then)
				}
			}
		})
	}
}
