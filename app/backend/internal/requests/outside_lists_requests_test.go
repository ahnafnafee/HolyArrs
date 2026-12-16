package requests

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// requestList saves a list that makes Requests, as a new person in role
// with perms.
func requestList(t *testing.T, e *env, in OutsideListInput, role, perms string) domain.OutsideList {
	t.Helper()
	var uid int64
	err := e.s.Write(context.Background(), func(tx *sql.Tx) error {
		var err error
		uid, err = database.Insert(tx, "users", &domain.User{Name: "kim", Role: role, State: "active", Perms: perms}, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	on := true
	in.MakeRequests = &on
	l, err := AddOutsideList(context.Background(), e.s, in, domain.Actor{Kind: "user", ID: uid})
	if err != nil {
		t.Fatal(err)
	}
	asks := &Service{Store: e.s, Library: e.svc.Library, Metadata: e.svc.Metadata, Now: e.svc.Now}
	e.svc.Asks = func() *Service { return asks }
	t.Cleanup(asks.Wait)
	return l
}

func allAsks(t *testing.T, e *env) []domain.Ask {
	t.Helper()
	as, err := database.Select[domain.Ask](context.Background(), e.s.Read(), "asks", "1=1 ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	return as
}

func TestSync_RequestListAsksOnceAndAddsNothing(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := library.AddNeverAdd(ctx, e.s, mediafiles.NeverAdd{SourceIDs: map[string]string{"tmdb": "900003"}, Name: "Quiet Orchard"}, domain.System); err != nil {
		t.Fatal(err)
	}
	l := requestList(t, e, OutsideListInput{Name: "Lab list", Kind: ListTMDB, Ref: "42"}, "member", `["ask"]`)
	res, err := e.svc.Sync(ctx, l.ID, domain.System)
	if err != nil || res.Requested != 1 || res.Added != 0 || res.NeverAdd != 1 || res.Failed != 0 {
		t.Fatalf("result %+v %v", res, err)
	}
	as := allAsks(t, e)
	if len(as) != 1 || as[0].State != domain.AskAsked || as[0].TMDBID != "900002" || len(titles(t, e.s)) != 0 {
		t.Fatalf("asks %+v", as)
	}
	got, _ := GetOutsideList(ctx, e.s.Read(), l.ID)
	if !got.MakeRequests || !strings.Contains(got.LastResult, "1 requested") {
		t.Fatalf("list %+v", got)
	}
	// A removed Request is not made again.
	if err := e.s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec("DELETE FROM asks"); return err }); err != nil {
		t.Fatal(err)
	}
	res, err = e.svc.Sync(ctx, l.ID, domain.System)
	if err != nil || res.Requested != 0 || res.Already != 1 || len(allAsks(t, e)) != 0 {
		t.Fatalf("second %+v %v", res, err)
	}
}

func TestSync_RequestListFollowsAutoApproveAndSkipsTurnedDown(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	l := requestList(t, e, OutsideListInput{Name: "Lab list", Kind: ListTMDB, Ref: "42"}, "owner", "")
	res, err := e.svc.Sync(ctx, l.ID, domain.System)
	if err != nil || res.Requested != 2 {
		t.Fatalf("result %+v %v", res, err)
	}
	for _, a := range allAsks(t, e) {
		if a.State == domain.AskAsked {
			t.Fatalf("the owner's ask was not approved: %+v", a)
		}
	}
	// Another list naming a turned down title leaves it turned down.
	if err := e.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE asks SET state = ?", domain.AskTurnedDown)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	on := true
	other, err := AddOutsideList(ctx, e.s, OutsideListInput{Name: "Again", Kind: ListTMDB, Ref: "42", MakeRequests: &on}, l.UpdatedBy)
	if err != nil {
		t.Fatal(err)
	}
	res, err = e.svc.Sync(ctx, other.ID, domain.System)
	if err != nil || res.Requested != 0 || res.Already != 2 || len(allAsks(t, e)) != 2 {
		t.Fatalf("other %+v %v", res, err)
	}
}

func TestSync_RequestListWithRequestsOff(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	l := requestList(t, e, OutsideListInput{Name: "Lab list", Kind: ListTMDB, Ref: "42"}, "owner", "")
	e.svc.RequestsOn = func() bool { return false }
	if _, err := e.svc.Sync(ctx, l.ID, domain.System); err == nil || len(allAsks(t, e)) != 0 || len(titles(t, e.s)) != 0 {
		t.Fatalf("synced with Requests off: %v", err)
	}
}

func TestSync_RequestListShows(t *testing.T) {
	e, _ := showEnv(t)
	ctx := context.Background()
	l := requestList(t, e, OutsideListInput{Name: "Shows", Kind: ListTMDB, Ref: "61", TitleKind: "show"}, "member", `["ask"]`)
	res, err := e.svc.Sync(ctx, l.ID, domain.System)
	if err != nil || res.Requested != 3 || res.Failed != 0 || len(titles(t, e.s)) != 0 {
		t.Fatalf("result %+v %v", res, err)
	}
	res, err = e.svc.Sync(ctx, l.ID, domain.System)
	if err != nil || res.Requested != 0 || res.Already != 3 || len(allAsks(t, e)) != 3 {
		t.Fatalf("second %+v %v", res, err)
	}
}

func TestSync_RequestListNeedsSomeoneWhoMayAsk(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	l := requestList(t, e, OutsideListInput{Name: "Lab list", Kind: ListTMDB, Ref: "42"}, "member", `[]`)
	if _, err := e.svc.Sync(ctx, l.ID, domain.System); err == nil {
		t.Fatal("synced without anyone to ask as")
	}
	if got, _ := GetOutsideList(ctx, e.s.Read(), l.ID); got.LastError == "" || len(allAsks(t, e)) != 0 {
		t.Fatalf("list %+v", got)
	}
}

func TestSync_SwitchedBackListLeavesRequestedTitlesToTheirRequest(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	l := requestList(t, e, OutsideListInput{Name: "Lab list", Kind: ListTMDB, Ref: "42"}, "member", `["ask"]`)
	if res, err := e.svc.Sync(ctx, l.ID, domain.System); err != nil || res.Requested != 2 {
		t.Fatalf("result %+v %v", res, err)
	}
	off := false
	in := OutsideListInput{Name: l.Name, Kind: l.Kind, Ref: l.Ref, MakeRequests: &off}
	if _, err := EditOutsideList(ctx, e.s, l.ID, in, domain.System); err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.Sync(ctx, l.ID, domain.System)
	if err != nil || res.Added != 0 || res.Already != 2 || len(titles(t, e.s)) != 0 {
		t.Fatalf("switched back %+v %v", res, err)
	}
}
