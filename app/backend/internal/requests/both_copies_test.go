package requests

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

func giveBoth(t *testing.T, r *rig, userID int64) {
	t.Helper()
	if err := SetPersonQualities(context.Background(), r.st, userID, PersonQualities{MovieBoth: true, ShowBoth: true}); err != nil {
		t.Fatal(err)
	}
}

func versionCounts(t *testing.T, r *rig, titleID int64) (all, fourK int) {
	t.Helper()
	if err := r.st.Read().QueryRow(`SELECT count(*), count(*) FILTER (WHERE four_k) FROM versions WHERE title_id = ?`, titleID).Scan(&all, &fourK); err != nil {
		t.Fatal(err)
	}
	return all, fourK
}

// A person given both copies makes one plain request and gets two Versions,
// also without the ask_four_k permission.
func TestBothCopiesOnApproval(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	giveBoth(t, r, r.ana.UserID)
	ana := r.ana
	ana.NoFourK = true
	p, err := r.svc.Ask(ctx, ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	a, said, err := r.svc.ApproveSaying(ctx, p.Ask.ID, r.luis, ApproveOptions{})
	if err != nil || said != "" || a.TitleID == nil || a.FourK {
		t.Fatalf("%+v %q %v", a, said, err)
	}
	if all, fourK := versionCounts(t, r, *a.TitleID); all != 2 || fourK != 1 {
		t.Fatalf("versions %d, 4K %d", all, fourK)
	}
}

func TestBothCopiesOnAutoApproveShow(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	giveBoth(t, r, r.ana.UserID)
	ana := r.ana
	ana.AutoApproveShows = true
	p, err := r.svc.AskShow(ctx, ana, "tmdb:100", []int{1})
	if err != nil || p.Ask.TitleID == nil {
		t.Fatalf("%+v %v", p, err)
	}
	if cs := copies(t, r, *p.Ask.TitleID); len(cs) != 2 || cs[0].fourK || !cs[1].fourK {
		t.Fatalf("copies %+v", cs)
	}
}

// A 4K request from such a person brings the plain copy too.
func TestBothCopiesFromFourKRequest(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	giveBoth(t, r, r.ana.UserID)
	p, err := r.svc.Ask4K(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	a, err := r.svc.Approve(ctx, p.Ask.ID, r.luis, ApproveOptions{})
	if err != nil || a.TitleID == nil {
		t.Fatalf("%+v %v", a, err)
	}
	if all, fourK := versionCounts(t, r, *a.TitleID); all != 2 || fourK != 1 {
		t.Fatalf("versions %d, 4K %d", all, fourK)
	}
}

// Joining someone else's request, before or after it is approved, still
// brings the second copy.
func TestBothCopiesOnJoin(t *testing.T) {
	for _, after := range []bool{false, true} {
		r := newRig(t)
		ctx := context.Background()
		giveBoth(t, r, r.ana.UserID)
		first, err := r.svc.Ask(ctx, r.bo, "693134")
		if err != nil {
			t.Fatal(err)
		}
		if !after {
			if _, err := r.svc.Ask(ctx, r.ana, "693134"); err != nil {
				t.Fatal(err)
			}
		}
		a, err := r.svc.Approve(ctx, first.Ask.ID, r.luis, ApproveOptions{})
		if err != nil || a.TitleID == nil {
			t.Fatalf("%+v %v", a, err)
		}
		if after {
			if _, err := r.svc.Ask(ctx, r.ana, "693134"); err != nil {
				t.Fatal(err)
			}
		}
		if all, fourK := versionCounts(t, r, *a.TitleID); all != 2 || fourK != 1 {
			t.Fatalf("after approval %v: versions %d, 4K %d", after, all, fourK)
		}
	}
}

// A title added by hand with only its plain copy: their request is for the
// 4K one.
func TestBothCopiesFillsMissingFourK(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	if _, err := library.AddMovie(ctx, r.st, movie("Dune: Part Two", 2024, "693134"), library.AddOptions{}, nil, r.clock, domain.System); err != nil {
		t.Fatal(err)
	}
	giveBoth(t, r, r.ana.UserID)
	ana := r.ana
	ana.AutoApprove = true
	p, err := r.svc.Ask(ctx, ana, "693134")
	if err != nil || !p.Ask.FourK || p.Ask.TitleID == nil {
		t.Fatalf("%+v %v", p, err)
	}
	if all, fourK := versionCounts(t, r, *p.Ask.TitleID); all != 2 || fourK != 1 {
		t.Fatalf("versions %d, 4K %d", all, fourK)
	}
}

// A movie the owner's Plex already holds: their request fetches only the 4K
// copy, never the plain one again.
func TestBothCopiesOwnedOnServerGetsOnlyFourK(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	ownOn(t, r, "Plex", [2]string{"movie", "tmdb:693134"})
	giveBoth(t, r, r.ana.UserID)
	p, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil || !p.Ask.FourK {
		t.Fatalf("%+v %v", p, err)
	}
	a, err := r.svc.Approve(ctx, p.Ask.ID, r.luis, ApproveOptions{})
	if err != nil || a.TitleID == nil {
		t.Fatalf("%+v %v", a, err)
	}
	if all, fourK := versionCounts(t, r, *a.TitleID); all != 1 || fourK != 1 {
		t.Fatalf("versions %d, 4K %d", all, fourK)
	}
}

// Without the switch nothing changes: one request, one copy.
func TestBothCopiesOffKeepsOneCopy(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	p, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	a, err := r.svc.Approve(ctx, p.Ask.ID, r.luis, ApproveOptions{})
	if err != nil || a.TitleID == nil {
		t.Fatalf("%+v %v", a, err)
	}
	if all, fourK := versionCounts(t, r, *a.TitleID); all != 1 || fourK != 0 {
		t.Fatalf("versions %d, 4K %d", all, fourK)
	}
}
