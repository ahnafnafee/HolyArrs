package importer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// One track's place is taken, one file has a name HolyArrs cannot read, one
// goes in. Replace it on the first asks for the clear while the download
// still holds the only copy of the second.
func TestTrackFileLeftAfterReplaceIt(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		second string
		left   bool
	}{
		"a name HolyArrs cannot read": {"glss rvr.flac", true},
		"a number the album lacks":    {"07 - Glss Rvr.flac", true},
		"every track went in":         {"02 - Glass River.flac", false},
		"only a number, taken twice":  {"Side B/01.flac", true},
		"a second copy of track 3":    {"03 - Night Train (live).flac", false},
		"no file for the track":       {"cover.jpg", false},
	} {
		t.Run(name, func(t *testing.T) {
			w := albumSetup(t, 1, "01 - Dawn.flac", c.second, "03 - Night Train.flac")
			asked := 0
			var left bool
			im := &Importer{Store: w.s, OnImported: func(ctx context.Context, id int64) {
				var err error
				if left, err = mediafiles.TrackFileLeft(ctx, w.s.Read(), id, w.slots); err != nil {
					t.Fatal(err)
				}
				asked++
			}}
			plan, err := im.Import(ctx, w.dlID, true, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			var target string
			for _, s := range plan.Plan {
				if filepath.Base(s.SourceFile) == "01 - Dawn.flac" {
					target = s.TargetPath
				}
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, []byte("in the way"), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			if st := w.state(t, 0); st != mediafiles.SlotNeedsADecision || asked != 0 {
				t.Fatalf("track 1 is %s, asked for the clear %d times", st, asked)
			}
			if r, err := im.ReplaceTaken(ctx, w.slots[0], w.dlID, domain.System); err != nil || r.Outcome != "placed" {
				t.Fatalf("replace %+v %v", r, err)
			}
			if asked != 1 || left != c.left {
				t.Fatalf("asked %d times, a track's file left %v, want %v (track 2 is %s)", asked, left, c.left, w.state(t, 1))
			}
		})
	}
}

// A bonus track beside a whole album holds nothing: every wanted track is in.
func TestTrackFileLeftIgnoresABonusTrack(t *testing.T) {
	ctx := context.Background()
	w := albumSetup(t, 1, "01 - Dawn.flac", "02 - Glass River.flac", "03 - Night Train.flac", "09 - Hidden Song.flac")
	imp, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("import %v %v", imp.State, err)
	}
	if left, err := mediafiles.TrackFileLeft(ctx, w.s.Read(), w.dlID, w.slots); err != nil || left {
		t.Fatalf("left %v %v", left, err)
	}
}

// A bare number of a track that is already in may be another track's file, as
// with a folder per side; with a name to back it, it is what it says.
func TestPlanTracksUnreadNumberOfATrackNotWanted(t *testing.T) {
	album := AlbumTarget{LibraryPath: t.TempDir(), Tracks: []Track{{SlotID: 1, Disc: 1, Number: 1, Name: "Dawn"}, {SlotID: 2, Disc: 1, Number: 2, Name: "Glass River", Wanted: true}}}
	for file, want := range map[string]bool{"Side B/01.flac": true, "01 - Dawn.flac": false} {
		steps := PlanTracks([]Candidate{{Path: filepath.FromSlash("/dl/" + file), Size: 2048}}, album)
		if len(steps) != 1 || steps[0].Method != "skip" || steps[0].Unread != want {
			t.Fatalf("%s: %+v, want unread %v", file, steps, want)
		}
	}
}
