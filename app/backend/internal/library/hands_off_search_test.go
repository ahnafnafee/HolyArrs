package library

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// gatedQueue gives svc a queue that holds Jobs the way the running app does.
// It is not started, so what is queued first waits as it would over a restart.
func gatedQueue(t *testing.T, s *database.Store, svc *Service) (*jobs.Queue, *parts.Control) {
	t.Helper()
	c := &parts.Control{Store: s, Reg: jobs.NewRegistry()}
	if err := c.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	q := jobs.New(s, jobs.Options{Workers: 2, PollInterval: 5 * time.Millisecond, BaseBackoff: 10 * time.Millisecond})
	q.SetGate(c)
	svc.Queue = q
	svc.Register(q)
	for _, kind := range []string{KindSearchSlot, jobs.KindSearchMissing} {
		q.Handle(kind, func(context.Context, *jobs.Run) error { return nil })
	}
	return q, c
}

func startQueue(t *testing.T, q *jobs.Queue) {
	t.Helper()
	if err := q.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.Stop)
}

func jobsIn(t *testing.T, s *database.Store, kind, state string) int {
	t.Helper()
	var n int
	if err := s.Read().QueryRow("SELECT count(*) FROM jobs WHERE kind = ? AND state = ?", kind, state).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func waitJob(t *testing.T, s *database.Store, kind, state string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if jobsIn(t, s, kind, state) > 0 {
			return
		}
	}
	js, _ := database.Select[domain.Job](context.Background(), s.Read(), "jobs", "1=1 ORDER BY id")
	t.Fatalf("no %s Job got %s: %+v", kind, state, js)
}

func folderLooks(t *testing.T, s *database.Store) int {
	t.Helper()
	var n int
	if err := s.ReadEvents().QueryRow("SELECT count(*) FROM events WHERE kind = ?", domain.EventFolderScanned).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A movie added with Search when added is searched in hands-off mode too,
// and its folder is left alone: whether the mode was on before the add, was
// turned on while the add's Jobs waited, or held a scan before a restart.
func TestHandsOffAddSearches(t *testing.T) {
	cases := []struct {
		name       string
		before     bool // on before the add
		after      bool // turned on once the add is queued
		scanQueued bool // the refresh ran already and only the scan waits
		search     bool
	}{
		{"on before the add", true, true, false, true},
		{"turned on between add and search", false, true, false, true},
		{"a scan held from before", true, true, true, true},
		{"added without a search", true, true, false, false},
		{"turned off again before the scan", true, false, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := open(t)
			ctx := context.Background()
			addFolder(t, s)
			if err := parts.SetHandsOff(ctx, s, nil, tc.before, domain.System); err != nil {
				t.Fatal(err)
			}
			svc := &Service{Store: s, Metadata: &metadata.Static{Movies: []metadata.Movie{dune}}, Now: func() time.Time { return now }}
			q, c := gatedQueue(t, s, svc)
			id, jid, err := svc.Add(ctx, dune, AddOptions{SearchOnAdd: tc.search}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			if tc.scanQueued {
				var refresh domain.Job
				if err := database.Get(ctx, s.Read(), "jobs", jid, &refresh); err != nil {
					t.Fatal(err)
				}
				if err := svc.RunNextStep(ctx, &jobs.Run{Job: refresh}, id); err != nil {
					t.Fatal(err)
				}
				if err := s.Write(ctx, func(tx *sql.Tx) error {
					_, err := tx.Exec("UPDATE jobs SET state = 'done' WHERE id = ?", jid)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			if err := parts.SetHandsOff(ctx, s, c, tc.after, domain.System); err != nil {
				t.Fatal(err)
			}
			startQueue(t, q)
			waitJob(t, s, KindScanTitle, "done")
			if tc.search {
				waitJob(t, s, KindSearchSlot, "done")
			} else if n := jobsIn(t, s, KindSearchSlot, "queued") + jobsIn(t, s, KindSearchSlot, "done"); n != 0 {
				t.Fatalf("%d searches nobody asked for", n)
			}
			if n := folderLooks(t, s); (n > 0) == tc.after {
				t.Fatalf("hands-off %v: folder looked at %d times", tc.after, n)
			}
		})
	}
}

// An artist's scan takes in the files on disk before the search. In
// hands-off mode the search goes ahead and the files wait: they are taken in
// once the mode is off, and never for an artist removed meanwhile.
func TestHandsOffArtistFilesWait(t *testing.T) {
	for _, removed := range []bool{false, true} {
		t.Run(map[bool]string{false: "still there", true: "removed meanwhile"}[removed], func(t *testing.T) {
			svc, s, _, lf := musicService(t)
			ctx := context.Background()
			labMusicFolder(t, lf.Path)
			if err := parts.SetHandsOff(ctx, s, nil, true, domain.System); err != nil {
				t.Fatal(err)
			}
			q, c := gatedQueue(t, s, svc)
			id, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{LibraryFolderID: lf.ID, WhyAdded: "by_hand", SearchAfter: true}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			startQueue(t, q)
			waitJob(t, s, jobs.KindSearchMissing, "done")
			files := func() (n int) {
				t.Helper()
				if err := s.Read().QueryRow("SELECT count(*) FROM files WHERE version_id IN (SELECT id FROM versions WHERE title_id = ?)", id).Scan(&n); err != nil {
					t.Fatal(err)
				}
				return n
			}
			if n := files(); n != 0 || jobsIn(t, s, KindRescanTitle, "queued") != 1 {
				t.Fatalf("in hands-off mode: %d files taken in, %d rescans waiting", n, jobsIn(t, s, KindRescanTitle, "queued"))
			}
			if removed {
				if _, err := svc.Remove(ctx, id, RemoveChoice{}, true, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			if err := parts.SetHandsOff(ctx, s, c, false, domain.System); err != nil {
				t.Fatal(err)
			}
			waitJob(t, s, KindRescanTitle, "done")
			if n := files(); (n > 0) == removed {
				t.Fatalf("after hands-off mode: %d files taken in", n)
			}
		})
	}
}
