package requests

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Without the ask_four_k permission the 4K line is not offered and
// every way of asking for 4K is refused; plain asks still work.
func TestNoFourKPermissionHidesAndRefusesFourK(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	ana := r.ana
	ana.NoFourK = true
	set, _ := ReadSettings(ctx, r.st.Read())
	for _, kind := range []string{"movie", "show"} {
		ls, _ := qualityLines(ctx, r.st.Read(), set, kind)
		if got := ids(offered(ls, ana, kind)); got != "standard" {
			t.Fatalf("%s offered %s", kind, got)
		}
	}
	if _, err := r.svc.AskQuality(ctx, ana, "693134", QualityFourK); !errors.Is(err, ErrQualityNotOffered) {
		t.Fatalf("4K line: %v", err)
	}
	if _, err := r.svc.Ask4K(ctx, ana, "693134"); !errors.Is(err, ErrQualityNotOffered) {
		t.Fatalf("Ask4K: %v", err)
	}
	if _, err := r.svc.AskShowFourK(ctx, ana, "tmdb:100", []int{1}, nil, false); !errors.Is(err, ErrQualityNotOffered) {
		t.Fatalf("AskShowFourK: %v", err)
	}
	if res, err := r.svc.AskQuality(ctx, ana, "693134", ""); err != nil || res.Ask.FourK {
		t.Fatalf("plain ask %+v %v", res.Ask, err)
	}
}

// A 4K line the owner moved to the front does not stand in as the first line
// for someone without 4K.
func TestNoFourKPermissionNeverFallsBackToFourK(t *testing.T) {
	lines := []QualityLine{{ID: QualityFourK, Ready: true}, {ID: QualityStandard, Hidden: true, Ready: true}}
	if got := offered(lines, Person{NoFourK: true}, "movie"); len(got) != 0 {
		t.Fatalf("offered %+v", got)
	}
	if got := ids(offered(lines, Person{}, "movie")); got != "4k" {
		t.Fatalf("with 4K offered %s", got)
	}
}

// The signed-in person holds NoFourK exactly when they lack ask_four_k; the
// owner always may ask for 4K.
func TestPersonOfReadsAskFourK(t *testing.T) {
	for name, c := range map[string]struct {
		who  webserver.Caller
		want bool
	}{
		"member without": {webserver.Caller{UserID: 2, Role: webserver.RoleMember, Perms: []webserver.Perm{webserver.PermAsk}}, true},
		"member with":    {webserver.Caller{UserID: 2, Role: webserver.RoleMember, Perms: []webserver.Perm{webserver.PermAsk, webserver.PermAskFourK}}, false},
		"owner":          {webserver.Caller{UserID: 1, Role: webserver.RoleOwner}, false},
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req = req.WithContext(webserver.ContextWith(req.Context(), c.who))
		if got := PersonOf(req, nil, nil).NoFourK; got != c.want {
			t.Errorf("%s: NoFourK %v", name, got)
		}
	}
	if p := personOf(2, "ana", "member", `["ask"]`, ""); p == nil || !p.NoFourK {
		t.Errorf("watchlist person without 4K %+v", p)
	}
	if p := personOf(2, "ana", "member", `["ask","ask_four_k"]`, ""); p == nil || p.NoFourK {
		t.Errorf("watchlist person with 4K %+v", p)
	}
}
