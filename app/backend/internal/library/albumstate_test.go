package library

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An album says "missing" only when it counts missing tracks.
func TestAlbumStateAgreesWithMissingCount(t *testing.T) {
	album := mediafiles.Part{Included: true, KeepUpToDate: true}
	for _, c := range []struct {
		slot    mediafiles.SlotState
		keep    bool
		state   string
		missing int
	}{
		{mediafiles.SlotWanted, true, "missing", 1},
		{mediafiles.SlotSearching, true, "missing", 1},
		{mediafiles.SlotHeld, true, "missing", 1},
		{mediafiles.SlotRejected, true, "missing", 1},
		{mediafiles.SlotWanted, false, "not_kept", 0},
		{mediafiles.SlotRemoved, true, "not_kept", 0},
		{mediafiles.SlotNone, true, "not_kept", 0},
		{mediafiles.SlotChosen, true, "downloading", 0},
		{mediafiles.SlotDownloading, true, "downloading", 0},
		{mediafiles.SlotStalled, true, "downloading", 0},
		{mediafiles.SlotImporting, true, "downloading", 0},
		{mediafiles.SlotFailed, true, "failed", 0},
		{mediafiles.SlotNeedsADecision, true, "failed", 0},
	} {
		got := summarise(album, nil, []trackState{{keep: c.keep, state: string(c.slot)}})
		if got.State != c.state || got.Missing != c.missing {
			t.Errorf("%q kept=%v: %s with %d missing, want %s with %d", c.slot, c.keep, got.State, got.Missing, c.state, c.missing)
		}
	}
	// A track whose file is gone from disk is not in the Library.
	have, gone := trackState{keep: true, state: "in_library"}, trackState{keep: true, state: "in_library", gone: true}
	if a := summarise(album, nil, []trackState{have, gone}); a.State != "partial" || a.InLibrary != 1 || a.FileMissing != 1 {
		t.Errorf("one file gone: %+v", a)
	}
	if a := summarise(album, nil, []trackState{gone}); a.State != "missing" || a.InLibrary != 0 || a.FileMissing != 1 {
		t.Errorf("every file gone: %+v", a)
	}
	// One track not out, the rest not kept.
	got := summarise(album, nil, []trackState{{state: string(mediafiles.SlotNotOutYet)}, {state: string(mediafiles.SlotRemoved)}})
	if got.State != "not_out_yet" {
		t.Errorf("part not out: %s", got.State)
	}
}
