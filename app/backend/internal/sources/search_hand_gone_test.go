package sources

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// libraryCopy puts the Slot In library with a main File in the given state.
func libraryCopy(t *testing.T, f fixture, state string, protected bool) {
	t.Helper()
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		var versionID int64
		if err := tx.QueryRow("SELECT version_id FROM slots WHERE id = ?", f.slotID).Scan(&versionID); err != nil {
			return err
		}
		fl := &mediafiles.File{Protected: protected, SlotIDs: []int64{f.slotID}, VersionID: versionID, RelativePath: "Dune Part Two (2024)/Dune.mkv",
			Size: 1, AddedAt: time.Now(), Languages: []string{}, MediaInfo: map[string]any{}, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: state}
		if _, err := database.Insert(tx, "files", fl, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET file_id = ?, good_enough = 1, state = ?, last_reason = 'placed by hardlink' WHERE id = ?", fl.ID, mediafiles.SlotInLibrary, f.slotID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func searchOnce(t *testing.T, f fixture, byHand bool) domain.Job {
	t.Helper()
	params := map[string]any{}
	if byHand {
		params["by_hand"] = true
	}
	return runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, params)
}

// A person's search for a copy whose file is gone from disk looks for a new
// one and chooses it.
func TestHandle_HandSearchCopyGoneChooses(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now().Add(-48*time.Hour), 10, "")))
	f := seed(t, lf.url(t))
	libraryCopy(t, f, "missing", false)
	j := searchOnce(t, f, true)
	if _, skipped := j.Result["skipped"]; skipped || slotState(t, f).State != mediafiles.SlotChosen {
		t.Fatalf("slot %s, result %v", slotState(t, f).State, j.Result)
	}
}

// When nothing passes, the Slot goes back In library, not Wanted, so
// automatic searches still leave it alone.
func TestHandle_HandSearchCopyGoneNothingStaysInLibrary(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf())
	f := seed(t, lf.url(t))
	libraryCopy(t, f, "missing", false)
	j := searchOnce(t, f, true)
	if _, skipped := j.Result["skipped"]; skipped {
		t.Fatalf("hand search skipped: %v", j.Result)
	}
	if got := slotState(t, f).State; got != mediafiles.SlotInLibrary {
		t.Fatalf("slot went to %s", got)
	}
}

// Searches HolyArrs runs on its own, a copy still on disk and a protected
// copy are skipped as before.
func TestHandle_CopyGoneSkipped(t *testing.T) {
	for _, tc := range []struct {
		name, state string
		byHand      bool
		protected   bool
		why         string
	}{
		{"automatic", "missing", false, false, "slot is in_library"},
		{"on disk", "present", true, false, "slot is in_library"},
		{"protected", "missing", true, true, "the copy in this Slot is protected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lf := &liveFeed{}
			lf.set(feedOf(item(web1080, time.Now().Add(-48*time.Hour), 10, "")))
			f := seed(t, lf.url(t))
			libraryCopy(t, f, tc.state, tc.protected)
			j := searchOnce(t, f, tc.byHand)
			if j.Result["skipped"] != tc.why || slotState(t, f).State != mediafiles.SlotInLibrary {
				t.Fatalf("slot %s, result %v", slotState(t, f).State, j.Result)
			}
		})
	}
}

// A hand search for a copy gone from disk cut off by a restart goes back In
// library, not Wanted, so automatic searches still leave it alone.
func TestSweepSearching_HandSearchCopyGoneBackInLibrary(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf())
	f := seed(t, lf.url(t))
	libraryCopy(t, f, "missing", false)
	if err := mediafiles.MoveSlot(context.Background(), f.s, f.slotID, mediafiles.SlotSearching, searchingGone, domain.System); err != nil {
		t.Fatal(err)
	}
	n, err := (&Searcher{Store: f.s}).SweepSearching(context.Background(), -time.Minute)
	if err != nil || n != 1 || slotState(t, f).State != mediafiles.SlotInLibrary {
		t.Fatalf("swept %d, err %v, slot %s", n, err, slotState(t, f).State)
	}
}
