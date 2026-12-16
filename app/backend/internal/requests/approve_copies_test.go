package requests

import (
	"context"
	"errors"
	"testing"
)

// One approval can add a further copy nobody asked for on its own.
func TestApproveAlsoAddsFurtherCopy(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	plain, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	got, said, err := r.svc.ApproveSaying(ctx, plain.Ask.ID, r.luis, ApproveOptions{AlsoCopies: []AlsoCopy{{Quality: QualityFourK}}})
	if err != nil || said != "" || got.TitleID == nil || got.FourK {
		t.Fatalf("approve %+v %q %v", got, said, err)
	}
	var all, fourK int
	if err := r.st.Read().QueryRow(`SELECT count(*), count(*) FILTER (WHERE label = '4K') FROM versions WHERE title_id = ?`, *got.TitleID).Scan(&all, &fourK); err != nil {
		t.Fatal(err)
	}
	if all != 2 || fourK != 1 {
		t.Fatalf("versions %d, 4K %d", all, fourK)
	}
}

// A further copy that is no line refuses the approval and leaves the ask.
func TestApproveAlsoUnknownLine(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	plain, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Approve(ctx, plain.Ask.ID, r.luis, ApproveOptions{AlsoCopies: []AlsoCopy{{Quality: "nope"}}}); !errors.Is(err, ErrQualityNotOffered) {
		t.Fatalf("err %v", err)
	}
}

// A 4K ask approved with the main copy ticked too adds the title as both asks
// would: the plain main copy, with 4K beside it.
func TestApproveFourKAlsoMainKeepsMainFirst(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	uhd, err := r.svc.Ask4K(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	got, said, err := r.svc.ApproveSaying(ctx, uhd.Ask.ID, r.luis, ApproveOptions{AlsoCopies: []AlsoCopy{{Quality: QualityStandard}}})
	if err != nil || said != "" || got.TitleID == nil || !got.FourK {
		t.Fatalf("approve %+v %q %v", got, said, err)
	}
	var mainFourK bool
	var all int
	if err := r.st.Read().QueryRow(`SELECT (SELECT four_k FROM versions WHERE title_id = ? ORDER BY id LIMIT 1), (SELECT count(*) FROM versions WHERE title_id = ?)`, *got.TitleID, *got.TitleID).Scan(&mainFourK, &all); err != nil {
		t.Fatal(err)
	}
	if mainFourK || all != 2 {
		t.Fatalf("main copy 4K %v, copies %d", mainFourK, all)
	}
}

// A show gets its further copy from one approval too.
func TestApproveAlsoShow(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	p, err := r.svc.AskShow(ctx, r.ana, "tmdb:100", []int{1})
	if err != nil {
		t.Fatal(err)
	}
	a, said, err := r.svc.ApproveSaying(ctx, p.Ask.ID, r.luis, ApproveOptions{AlsoCopies: []AlsoCopy{{Quality: QualityFourK}}})
	if err != nil || said != "" || a.TitleID == nil {
		t.Fatalf("%+v %q %v", a, said, err)
	}
	if cs := copies(t, r, *a.TitleID); len(cs) != 2 || !cs[0].main || cs[0].fourK || !cs[1].fourK {
		t.Fatalf("copies %+v", cs)
	}
}

// A further copy that cannot be added still approves the ask, and says so.
func TestApproveAlsoNotAddedSays(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	p, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	a, said, err := r.svc.ApproveSaying(ctx, p.Ask.ID, r.luis, ApproveOptions{AlsoCopies: []AlsoCopy{{Quality: QualityFourK, LibraryFolderID: 9999}}})
	if err != nil || said != AlsoNotAdded || a.State != "approved" {
		t.Fatalf("%s %q %v", a.State, said, err)
	}
}

// The same further copy twice is refused.
func TestApproveAlsoTwiceRefused(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	p, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Approve(ctx, p.Ask.ID, r.luis, ApproveOptions{AlsoCopies: []AlsoCopy{{Quality: QualityFourK}, {Quality: QualityFourK}}}); !errors.Is(err, ErrQualityNotOffered) {
		t.Fatalf("err %v", err)
	}
}

// The line being approved cannot come again as a further copy.
func TestApproveAlsoSameLineRefused(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	p, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Approve(ctx, p.Ask.ID, r.luis, ApproveOptions{AlsoCopies: []AlsoCopy{{Quality: QualityStandard}}}); !errors.Is(err, ErrQualityNotOffered) {
		t.Fatalf("err %v", err)
	}
}
