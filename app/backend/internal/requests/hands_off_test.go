package requests

import (
	"context"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// handsOffQueue is a queue that holds Jobs the way the running app does,
// with hands-off mode on and searches that end at once.
func handsOffQueue(t *testing.T, st *database.Store, lib *library.Service) *jobs.Queue {
	t.Helper()
	ctx := context.Background()
	c := &parts.Control{Store: st, Reg: jobs.NewRegistry()}
	if err := c.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := parts.SetHandsOff(ctx, st, c, true, domain.System); err != nil {
		t.Fatal(err)
	}
	q := jobs.New(st, jobs.Options{Workers: 1, PollInterval: 5 * time.Millisecond, BaseBackoff: 10 * time.Millisecond})
	q.SetGate(c)
	lib.Queue = q
	lib.Register(q)
	for _, kind := range []string{library.KindSearchSlot, jobs.KindSearchSeason, jobs.KindSearchMissing} {
		q.Handle(kind, func(context.Context, *jobs.Run) error { return nil })
	}
	return q
}

// waitSearch waits for a search Job of kind to have run, then checks that
// no Library folder was looked at.
func waitSearch(t *testing.T, st *database.Store, kind string) {
	t.Helper()
	n := 0
	for deadline := time.Now().Add(5 * time.Second); n == 0 && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if err := st.Read().QueryRow("SELECT count(*) FROM jobs WHERE kind = ? AND state = 'done'", kind).Scan(&n); err != nil {
			t.Fatal(err)
		}
	}
	if n == 0 {
		js, _ := database.Select[domain.Job](context.Background(), st.Read(), "jobs", "1=1 ORDER BY id")
		t.Fatalf("no %s ran: %+v", kind, js)
	}
	var looked int
	if err := st.ReadEvents().QueryRow("SELECT count(*) FROM events WHERE kind = ?", domain.EventFolderScanned).Scan(&looked); err != nil || looked != 0 {
		t.Fatalf("folders looked at in hands-off mode: %d %v", looked, err)
	}
}

// With Search when approved on, an approved request is searched at once in
// hands-off mode too, whether the owner approved it or it was automatic.
func TestHandsOffApprovedAskSearches(t *testing.T) {
	kinds := []struct {
		name   string
		rig    func(*testing.T) *rig
		ask    func(context.Context, *rig, Person) (Result, error)
		search string
	}{
		{"movie", newRig, func(ctx context.Context, r *rig, p Person) (Result, error) { return r.svc.Ask(ctx, p, "693134") }, library.KindSearchSlot},
		{"show", showRig, func(ctx context.Context, r *rig, p Person) (Result, error) {
			return r.svc.AskShow(ctx, p, "tmdb:100", []int{1})
		}, jobs.KindSearchMissing},
		{"music", musicRig, func(ctx context.Context, r *rig, p Person) (Result, error) {
			return r.svc.AskArtist(ctx, p, "mbid:"+mArtist, []string{mFirst})
		}, jobs.KindSearchMissing},
	}
	for _, k := range kinds {
		for _, auto := range []bool{false, true} {
			t.Run(k.name+map[bool]string{false: " by the owner", true: " automatic"}[auto], func(t *testing.T) {
				r := k.rig(t)
				ctx := context.Background()
				q := handsOffQueue(t, r.st, r.svc.Library)
				who := r.ana
				who.AutoApprove, who.AutoApproveShows = auto, auto
				res, err := k.ask(ctx, r, who)
				if err != nil {
					t.Fatal(err)
				}
				if !auto {
					if _, err := r.svc.Approve(ctx, res.Ask.ID, r.luis, ApproveOptions{}); err != nil {
						t.Fatal(err)
					}
				} else if res.Ask.State != domain.AskApproved {
					t.Fatalf("not approved: %+v", res.Ask)
				}
				if err := q.Start(ctx); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(q.Stop)
				waitSearch(t, r.st, k.search)
			})
		}
	}
}

// A list with Search when added searches what it adds in hands-off mode.
func TestHandsOffListAddSearches(t *testing.T) {
	for _, tc := range []struct{ kind, ref, search string }{
		{"movie", "42", library.KindSearchSlot},
		{"show", "61", jobs.KindSearchSeason},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			e, _ := showEnv(t)
			ctx := context.Background()
			if tc.kind == "movie" {
				e = setup(t)
			}
			q := handsOffQueue(t, e.s, e.svc.Library)
			l, err := AddOutsideList(ctx, e.s, OutsideListInput{Name: "Lab", Kind: ListTMDB, Ref: tc.ref, TitleKind: tc.kind, SearchOnAdd: true}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Added == 0 {
				t.Fatalf("sync %+v %v", res, err)
			}
			if err := q.Start(ctx); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(q.Stop)
			waitSearch(t, e.s, tc.search)
		})
	}
}
