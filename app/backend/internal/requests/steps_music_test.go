package requests

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// a music ask whose asked album is switched off, or left out of the artist
// later, says it is not kept up to date instead of Processing for good.
func TestAskStepAlbumNotKept(t *testing.T) {
	r := musicRig(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		if err := r.st.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	res, err := r.svc.AskArtist(ctx, r.ana, "mbid:"+mArtist, []string{mFirst})
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.svc.Approve(ctx, res.Ask.ID, r.luis, ApproveOptions{})
	if err != nil || got.TitleID == nil {
		t.Fatalf("approve %+v %v", got, err)
	}
	tid := *got.TitleID
	addTracks(t, r.st, tid, "First Light", 3, mediafiles.SlotWanted)
	addTracks(t, r.st, tid, "Second Wind", 2, mediafiles.SlotWanted)
	exec("UPDATE jobs SET state = 'done'")
	step := func(id int64) *Step {
		vs, _ := r.svc.Views(ctx, "a.id = ?", id)
		r.svc.AddSteps(ctx, vs, true)
		return vs[0].Step
	}
	if s := step(res.Ask.ID); s == nil || s.Kind != "waiting" {
		t.Fatalf("kept and missing %+v", s)
	}
	exec("UPDATE parts SET keep_up_to_date = 0 WHERE title_id = ? AND name = 'First Light'", tid)
	if s := step(res.Ask.ID); s == nil || s.Kind != "not_kept" {
		t.Errorf("asked album switched off: %+v, want not_kept", s)
	}
	exec("UPDATE parts SET keep_up_to_date = 1, included = 0 WHERE title_id = ? AND name = 'First Light'", tid)
	if s := step(res.Ask.ID); s == nil || s.Kind != "not_kept" {
		t.Errorf("asked album left out (included = 0): %+v, want not_kept", s)
	}
}

// A whole-artist ask: an album the artist leaves out is not the ask's.
func TestAskStepWholeArtistLeftOutAlbum(t *testing.T) {
	r := musicRig(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		if err := r.st.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	res, err := r.svc.AskArtist(ctx, r.ana, "mbid:"+mArtist, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.svc.Approve(ctx, res.Ask.ID, r.luis, ApproveOptions{})
	if err != nil || got.TitleID == nil {
		t.Fatalf("approve %+v %v", got, err)
	}
	tid := *got.TitleID
	addTracks(t, r.st, tid, "First Light", 2, mediafiles.SlotInLibrary)
	addTracks(t, r.st, tid, "Live Night", 2, mediafiles.SlotWanted)
	exec("UPDATE jobs SET state = 'done'")
	exec("UPDATE parts SET included = 0 WHERE title_id = ? AND name = 'Live Night'", tid)
	vs, _ := r.svc.Views(ctx, "a.id = ?", res.Ask.ID)
	r.svc.AddSteps(ctx, vs, true)
	if s := vs[0].Step; s != nil && s.Kind == "not_kept" {
		t.Errorf("whole-artist ask with a left-out album it never named: %+v", s)
	}
}
