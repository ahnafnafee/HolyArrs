package requests

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestAutoApproveIsPerKind(t *testing.T) {
	for _, c := range []struct {
		name                  string
		p                     Person
		show, fourK, approved bool
	}{
		{"movies only, movie", Person{AutoApprove: true}, false, false, true},
		{"movies only, show", Person{AutoApprove: true}, true, false, false},
		{"shows only, movie", Person{AutoApproveShows: true}, false, false, false},
		{"shows only, show", Person{AutoApproveShows: true}, true, false, true},
		{"4K needs the 4K switch", Person{AutoApproveShows: true}, true, true, false},
		{"4K with its kind", Person{AutoApproveShows: true, AutoApproveFourK: true}, true, true, true},
		{"4K without its kind", Person{AutoApprove: true, AutoApproveFourK: true}, true, true, false},
	} {
		if got := c.p.autoApproves(c.show, c.fourK); got != c.approved {
			t.Errorf("%s: %v, want %v", c.name, got, c.approved)
		}
	}
}

func TestOwnerShowSwitchLeavesMoviesAlone(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	owner := r.ana
	owner.Owner, owner.AutoApprove, owner.AutoApproveShows = true, true, true
	s, err := ReadSettings(ctx, r.st.Read())
	if err != nil || !s.OwnerAutoApproveShows {
		t.Fatalf("default %+v %v", s, err)
	}
	s.OwnerAutoApproveShows = false
	if err := SaveSettings(ctx, r.st, s, domain.System); err != nil {
		t.Fatal(err)
	}
	if r.svc.autoApproves(ctx, owner, true, false) || !r.svc.autoApproves(ctx, owner, false, false) {
		t.Fatal("the show switch should hold shows only")
	}
}
