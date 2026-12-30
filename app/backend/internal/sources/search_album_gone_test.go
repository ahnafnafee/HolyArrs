package sources

import (
	"context"
	"database/sql"
	"net/url"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// goneAlbum has every track of Low Tide Atlas In library with a File gone
// from disk.
func goneAlbum(t *testing.T, ms *musicServer, protected bool) artistFix {
	t.Helper()
	f := seedArtist(t, ms.start(t))
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		for _, l := range ltaTracks {
			fl := &mediafiles.File{Protected: protected, SlotIDs: []int64{f.slots[l]}, VersionID: f.verID, RelativePath: l + ".flac", Size: 1, AddedAt: time.Now(),
				Languages: []string{}, MediaInfo: map[string]any{}, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "missing"}
			if _, err := database.Insert(tx, "files", fl, domain.System); err != nil {
				return err
			}
			if _, err := tx.Exec("UPDATE slots SET state = 'in_library', file_id = ? WHERE id = ?", fl.ID, f.slots[l]); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

// A person's album search looks for tracks whose files are gone from disk;
// an automatic one and a protected copy are left alone, and tracks nothing
// was found for rest In library.
func TestAlbumSearchTakesTracksGoneFromDisk(t *testing.T) {
	for _, c := range []struct {
		name            string
		hand, protected bool
		found           []string
		want            mediafiles.SlotState
		skipped         bool
	}{
		{name: "by hand", hand: true, found: []string{flac}, want: mediafiles.SlotChosen},
		{name: "nothing found", hand: true, want: mediafiles.SlotInLibrary},
		{name: "automatic", found: []string{flac}, want: mediafiles.SlotInLibrary, skipped: true},
		{name: "protected", hand: true, protected: true, found: []string{flac}, want: mediafiles.SlotInLibrary, skipped: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := goneAlbum(t, &musicServer{answer: func(url.Values) []string { return c.found }}, c.protected)
			p := map[string]any{}
			if c.hand {
				p["by_hand"], p["kept_only"] = true, true
			}
			j := f.albumJob(t, &Searcher{Store: f.s}, lta, p)
			if _, skipped := j.Result["skipped"]; skipped != c.skipped {
				t.Errorf("skipped %v, want %v: %+v", skipped, c.skipped, j.Result)
			}
			for _, l := range ltaTracks {
				if got := f.state(t, l); got != c.want {
					t.Errorf("%s is %s, want %s", l, got, c.want)
				}
			}
		})
	}
}

// An episode a season search already took for its gone File rests In library
// too when a second search finds nothing, never wanted.
func TestSecondSearchOfAGoneCopyRestsInLibrary(t *testing.T) {
	why := searchingGone
	sl := mediafiles.Slot{State: mediafiles.SlotSearching, LastReason: &why}
	if got := (&Searcher{}).restSlot(context.Background(), &sl, sl.State, false); got != mediafiles.SlotInLibrary {
		t.Errorf("rests %s", got)
	}
	why = "searching"
	if got := (&Searcher{}).restSlot(context.Background(), &sl, sl.State, false); got != mediafiles.SlotWanted {
		t.Errorf("an ordinary one rests %s", got)
	}
}
