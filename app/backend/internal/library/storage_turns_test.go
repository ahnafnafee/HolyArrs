package library

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Adds that finish out of order, fail, or hold the same folder twice never
// move the saved round robin turn back.
func TestRoundRobinTurnsOutOfOrder(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	a, b := addFolder(t, s), addFolder(t, s)
	fakeDisks(t, map[string]*fakeDisk{
		a.Path: {free: 10 * gib, size: 100 * gib, disk: "a"},
		b.Path: {free: 10 * gib, size: 100 * gib, disk: "b"},
	}, nil, nil)
	group(t, s, "Spread", 1, StrategyRoundRobin, 0, a.ID, b.ID)
	pick := func() (int64, *Turn) {
		t.Helper()
		lf, _, turn, err := TitleFolder(ctx, s, 0, "movie", 0, nil, false, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		return lf.ID, turn
	}
	want := func(step string, got, w int64) {
		t.Helper()
		if got != w {
			t.Fatalf("%s: got folder %d, want %d", step, got, w)
		}
	}

	// Reversed: the second add (b) is made first; the first (a) made later
	// does not save a back, so the next add goes to a after b.
	x, tx := pick()
	y, ty := pick()
	want("first", x, a.ID)
	want("second", y, b.ID)
	KeepTurn(ctx, s, ty)
	KeepTurn(ctx, s, tx)
	n, tn := pick()
	want("after reversed", n, a.ID)
	KeepTurn(ctx, s, tn)

	// A failure after a newer pick was made leaves the newer one: last saved
	// is a, so b then a.
	x, tx = pick()
	y, ty = pick()
	want("held b", x, b.ID)
	want("held a", y, a.ID)
	KeepTurn(ctx, s, ty)
	DropTurn(tx)
	n, tn = pick()
	want("after failure", n, b.ID)
	KeepTurn(ctx, s, tn)

	// Wrapped round: three held picks a, b, a. Letting go of the first a
	// keeps the third, so the next goes on from it to b.
	p1, t1 := pick()
	p2, t2 := pick()
	p3, t3 := pick()
	want("wrap 1", p1, a.ID)
	want("wrap 2", p2, b.ID)
	want("wrap 3", p3, a.ID)
	DropTurn(t1)
	n, tn = pick()
	want("after wrap", n, b.ID)
	for _, tt := range []*Turn{t2, t3, tn} {
		DropTurn(tt)
	}
	// Nothing was made: the saved turn (b) still leads to a.
	n, tn = pick()
	want("all dropped", n, a.ID)
	DropTurn(tn)
	if len(turns) != 0 {
		t.Fatalf("turns left held: %v", turns)
	}
}
