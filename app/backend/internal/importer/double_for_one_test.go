package importer

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A release holding two episodes can be picked for one of them, and the
// download then waits for that one alone. The file still holds the other, so
// an episode with no copy takes it too when nothing else is about to fill it.
func TestDoubleEpisodePickedForOneFillsBoth(t *testing.T) {
	w := showSetup(t, []int{1}, "Copper.Valley.S01E01E02.1080p.WEB.H264-HOLYARRS.mkv")
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("%v %+v", err, imp)
	}
	a, b := w.slot(t, 1), w.slot(t, 2)
	if a.FileID == nil {
		t.Fatalf("S01E01, the episode picked for, is %s with no file", a.State)
	}
	f := w.file(t, *a.FileID)
	if want := "Copper Valley (2025)/Season 1/Copper Valley - S01E01-E02 - The Mill + Flood 1080p WEB.mkv"; f.RelativePath != want {
		t.Fatalf("placed as %s, want %s", f.RelativePath, want)
	}
	if want := []int64{w.slots[1], w.slots[2]}; !slices.Equal(f.SlotIDs, want) {
		t.Errorf("%s fills Slots %v, want %v", f.RelativePath, f.SlotIDs, want)
	}
	if b.FileID == nil || *b.FileID != f.ID || b.State != a.State || b.GoodEnough != a.GoodEnough {
		t.Errorf("S01E02 is %s with file %v, want %s with file %d like S01E01", b.State, b.FileID, a.State, f.ID)
	}
}

// The import of a double picked for S01E01 is told as one of both episodes:
// History, alerts and media servers read the Slots off its event, and open
// pages follow the Slot message.
func TestDoubleEpisodePickedForOneTellsOfBoth(t *testing.T) {
	const name = "Copper.Valley.S01E01E02.1080p.WEB.H264-HOLYARRS"
	w := showSetup(t, []int{1}, name+".mkv")
	ctx := context.Background()
	other := w.otherDownload(t, "finished")
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'needs_a_decision', active_download_id = ?, last_reason = 'x' WHERE id = ?", other, w.slots[2])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	told := slotMessages{}
	im := &Importer{Store: w.s, Live: told}
	if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	b := w.slot(t, 2)
	if b.FileID == nil || b.ActiveDownloadID != nil || b.LastReason == nil || *b.LastReason == "x" {
		t.Fatalf("S01E02 still waits on its old decision: %+v", b)
	}
	if told[w.slots[2]] != b.State {
		t.Errorf("the pages were told S01E02 is %v, it is %s", told[w.slots[2]], b.State)
	}
	es, _, err := w.s.Events(ctx, database.EventFilter{Kinds: []string{"import_done"}})
	if err != nil || len(es) != 1 {
		t.Fatalf("import events %+v %v", es, err)
	}
	if want := "Import done: 1 placed (S01E01, S01E02)"; es[0].Summary != want {
		t.Errorf("History says %q, want %q", es[0].Summary, want)
	}
	want := []any{float64(w.slots[1]), float64(w.slots[2])}
	for _, k := range []string{"placed_slot_ids", "slot_ids"} {
		if got, _ := es[0].Data[k].([]any); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", k, es[0].Data[k], want)
		}
	}
}

// An episode the download was not grabbed for takes the shared file only
// while nothing else fills it: its own copy stays, and so does a search, a
// release waiting out its delay, a pick, a download or a removal.
func TestDoubleEpisodeLeavesABusyPartnerAlone(t *testing.T) {
	const name = "Copper.Valley.S01E01E02.1080p.WEB.H264-HOLYARRS"
	const oldRel = "Copper Valley (2025)/Season 1/Copper.Valley.S01E02.720p.HDTV.H264-OLD.mkv"
	cases := map[string]struct {
		state    mediafiles.SlotState
		file     bool
		download string
	}{
		"has a copy":                 {state: mediafiles.SlotInLibrary, file: true},
		"searching":                  {state: mediafiles.SlotSearching},
		"release waits out a delay":  {state: mediafiles.SlotHeld},
		"chosen":                     {state: mediafiles.SlotChosen},
		"downloading":                {state: mediafiles.SlotDownloading},
		"stalled":                    {state: mediafiles.SlotStalled},
		"decision, download running": {state: mediafiles.SlotNeedsADecision, download: "downloading"},
		"removed":                    {state: mediafiles.SlotRemoved},
	}
	for what, c := range cases {
		t.Run(what, func(t *testing.T) {
			w := showSetup(t, []int{1}, name+".mkv")
			ctx := context.Background()
			var dl, fileID *int64
			if c.download != "" {
				id := w.otherDownload(t, c.download)
				dl = &id
			}
			oldPath := filepath.Join(w.lib, filepath.FromSlash(oldRel))
			if c.file {
				write(t, oldPath, 4096)
			}
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				if c.file {
					id, err := database.Insert(tx, "files", &mediafiles.File{SlotIDs: []int64{w.slots[2]}, VersionID: w.vID, RelativePath: oldRel, Size: 4096,
						Languages: []string{}, MediaInfo: map[string]any{}, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}, domain.System)
					if err != nil {
						return err
					}
					fileID = &id
				}
				_, err := tx.Exec("UPDATE slots SET state = ?, file_id = ?, active_download_id = ? WHERE id = ?", c.state, fileID, dl, w.slots[2])
				return err
			}); err != nil {
				t.Fatal(err)
			}
			before := w.slot(t, 2)
			if _, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			a := w.slot(t, 1)
			if a.FileID == nil {
				t.Fatalf("S01E01, the episode picked for, is %s with no file", a.State)
			}
			if f := w.file(t, *a.FileID); !slices.Equal(f.SlotIDs, []int64{w.slots[1]}) {
				t.Errorf("the new file fills Slots %v, want S01E01 alone", f.SlotIDs)
			}
			if after := w.slot(t, 2); !reflect.DeepEqual(after, before) {
				t.Errorf("S01E02 changed from %+v to %+v", before, after)
			}
			if c.file {
				if old := w.file(t, *fileID); old.State != "present" || old.RelativePath != oldRel {
					t.Errorf("S01E02's own copy is %s at %s", old.State, old.RelativePath)
				}
				if fi, err := os.Stat(oldPath); err != nil || fi.Size() != 4096 {
					t.Errorf("S01E02's own copy on disk: %v %v", fi, err)
				}
			}
		})
	}
}

// Two doubles that share only an episode nobody picked are each still needed
// for their own episode; the shared one takes one of them.
func TestDoublesSharingASpareEpisodeBothPlace(t *testing.T) {
	w := showSetup(t, []int{1, 3}, "Copper.Valley.S01E01E02.1080p.WEB.H264-HOLYARRS.mkv", "Copper.Valley.S01E02E03.1080p.WEB.H264-HOLYARRS.mkv")
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("%v %+v", err, imp)
	}
	a, b, c := w.slot(t, 1), w.slot(t, 2), w.slot(t, 3)
	if a.FileID == nil || b.FileID == nil || c.FileID == nil || *a.FileID == *c.FileID || (*b.FileID != *a.FileID && *b.FileID != *c.FileID) {
		t.Fatalf("files %v, %v and %v for S01E01, S01E02 and S01E03", a.FileID, b.FileID, c.FileID)
	}
	holders := 0
	for _, id := range []int64{*a.FileID, *c.FileID} {
		if slices.Contains(w.file(t, id).SlotIDs, w.slots[2]) {
			holders++
		}
	}
	if holders != 1 {
		t.Errorf("%d files say they fill S01E02, want 1", holders)
	}
}

// A refused double leaves the partner's decision as it was.
func TestRefusedDoubleLeavesThePartnersDecision(t *testing.T) {
	w := showSetup(t, []int{1}, "Copper.Valley.S01E01E02.480p.WEB.H264-HOLYARRS.mkv")
	ctx := context.Background()
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'needs_a_decision', last_reason = 'x' WHERE id = ?", w.slots[2])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	before := w.slot(t, 2)
	imp, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System)
	if err != nil || imp.State != "rejected" {
		t.Fatalf("%v %+v", err, imp)
	}
	if after := w.slot(t, 2); !reflect.DeepEqual(after, before) {
		t.Errorf("S01E02 changed from %+v to %+v", before, after)
	}
	if got := imp.Plan[0].TargetSlotIDs; !slices.Equal(got, []int64{w.slots[1]}) {
		t.Errorf("the refused file was meant for Slots %v, want S01E01 alone", got)
	}
}

// A number in an episode's name can read as the end of a range: it does not
// say the file holds the others, so the ones nobody picked stay wanted.
func TestUnclearNumbersFillOnlyThePickedEpisode(t *testing.T) {
	for _, file := range []string{
		"Copper.Valley.S01E01-4.Days.2160p.WEB.H265-HOLYARRS.mkv",
		"[Grp] Copper Valley - 01 - 4 Days [1080p].mkv",
	} {
		t.Run(file, func(t *testing.T) {
			w := showSetup(t, []int{1}, file)
			ctx := context.Background()
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE items SET air_day = '2025-01-05', numbers = json_set(numbers, '$.absolute', json_extract(numbers, '$.episode'))")
				return err
			}); err != nil {
				t.Fatal(err)
			}
			imp, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System)
			if err != nil || imp.State != "done" {
				t.Fatalf("%v %+v", err, imp)
			}
			a := w.slot(t, 1)
			if a.FileID == nil {
				t.Fatalf("S01E01, the episode picked for, is %s with no file", a.State)
			}
			if f := w.file(t, *a.FileID); !slices.Equal(f.SlotIDs, []int64{w.slots[1]}) {
				t.Errorf("the file fills Slots %v, want S01E01 alone", f.SlotIDs)
			}
			for _, n := range []int{2, 3, 4} {
				if sl := w.slot(t, n); sl.State != mediafiles.SlotWanted || sl.FileID != nil {
					t.Errorf("S01E%02d is %s with file %v, want wanted with none", n, sl.State, sl.FileID)
				}
			}
		})
	}
}

// An air date shared by several episodes does not say which one the file holds:
// it waits for a decision and fills none of them.
func TestSharedAirDateFillsNoEpisode(t *testing.T) {
	w := showSetup(t, []int{1}, "Copper.Valley.2025.01.05.1080p.WEB.H264-HOLYARRS.mkv")
	ctx := context.Background()
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE items SET air_day = '2025-01-05'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if a := w.slot(t, 1); a.State != mediafiles.SlotNeedsADecision || a.FileID != nil {
		t.Errorf("S01E01 is %s with file %v, want a decision with none", a.State, a.FileID)
	}
	for _, n := range []int{2, 3, 4} {
		if sl := w.slot(t, n); sl.State != mediafiles.SlotWanted || sl.FileID != nil {
			t.Errorf("S01E%02d is %s with file %v, want wanted with none", n, sl.State, sl.FileID)
		}
	}
}

func TestListsEpisodes(t *testing.T) {
	for name, want := range map[string]bool{
		"Copper.Valley.S01E01E02.1080p.WEB":       true,
		"Copper.Valley.S01E01-E02.1080p.WEB":      true,
		"Copper.Valley.S01E01.S01E02.1080p.WEB":   true,
		"Copper.Valley.S01E01-E03.1080p.WEB":      true,
		"Copper.Valley.S01E09-10.1080p.WEB":       true,
		"Copper.Valley.1x01-1x02.1080p.WEB-GRP":   true,
		"Copper.Valley.1x01x02.1080p.WEB":         true,
		"Copper.Valley.1x01-02.1080p.WEB":         true,
		"[Grp] Copper Valley - 01-02 [1080p]":     true,
		"[Grp][Copper Valley][01-02][1080p]":      true,
		"Copper.Valley.S01E01.1080p.WEB":          false,
		"Copper.Valley.S01E01-2.Days.1080p.WEB":   false,
		"Copper.Valley.S01E01-4.Days.1080p.WEB":   false,
		"Copper.Valley.S01E01-24.Hours.1080p.WEB": false,
		"Copper.Valley.S01E01E02-4.Days.1080p":    false,
		"Copper.Valley.1x01-4.Days.1080p.WEB":     false,
		"[Grp] Copper Valley - 01 - 4 Days":       false,
		"Copper.Valley.2025.01.02.1080p.WEB":      false,
	} {
		if got := ListsEpisodes(name, releasename.Parse(name+".mkv", releasename.Hints{Show: true})); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}

// Only the episode picked for sets the smallest size a full video can have, so
// a partner never turns away a file that one would have taken: 60 MB is enough
// for its 45 minutes, 30 MB is not.
func TestDoubleIsSizedByTheEpisodePickedFor(t *testing.T) {
	const file = "Copper.Valley.S01E01E02.1080p.WEB.H264-HOLYARRS.mkv"
	for mb, state := range map[int]string{60: "done", 30: "rejected"} {
		t.Run(state, func(t *testing.T) {
			w := showSetup(t, []int{1}, file)
			ctx := context.Background()
			setFake(t, w.s, "import_size_floors", "true")
			write(t, filepath.Join(w.dl, packName, file), mb<<20)
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				if _, err := tx.Exec("UPDATE downloads SET files_seen = json_array(json_object('name', ?, 'size', ?)) WHERE id = ?", packName+"/"+file, mb<<20, w.dlID); err != nil {
					return err
				}
				_, err := tx.Exec("UPDATE items SET runtime = 45")
				return err
			}); err != nil {
				t.Fatal(err)
			}
			imp, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System)
			if err != nil || imp.State != state {
				t.Fatalf("%d MB: %v %+v, want %s", mb, err, imp, state)
			}
			if got := w.slot(t, 1).FileID != nil; got != (state == "done") {
				t.Errorf("%d MB: S01E01 has a file: %v", mb, got)
			}
			if want := "the file is 30 MB, too small to be the full video; likely a fake"; state == "rejected" && !slices.Contains(imp.Plan[0].Why, want) {
				t.Errorf("refused for %q, want %q", imp.Plan[0].Why, want)
			}
		})
	}
}

// Once a double fills both episodes, the next one picked for S01E01 replaces
// that copy for both, also when it gets the same Library name.
func TestSecondDoubleReplacesTheSharedCopy(t *testing.T) {
	const first = "Copper.Valley.S01E01E02.2160p.WEB.H265-HOLYARRS.mkv"
	for what, c := range map[string]struct {
		file string // "" imports the first download again
		busy bool   // S01E02 downloads a better copy meanwhile
		cut  bool   // the first try is cut short once the file is placed
	}{
		"proper":                      {file: "Copper.Valley.S01E01E02.PROPER.2160p.WEB.H265-OTHER.mkv"},
		"same name, other bytes":      {file: first},
		"same download again":         {},
		"partner downloads a new one": {file: first, busy: true},
		"cut short once":              {file: first, cut: true},
	} {
		t.Run(what, func(t *testing.T) {
			w := showSetup(t, []int{1}, first)
			ctx := context.Background()
			im := &Importer{Store: w.s}
			if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			old := w.slot(t, 2).FileID
			if old == nil || *old != *w.slot(t, 1).FileID {
				t.Fatalf("the first double did not fill both: %v", old)
			}
			rel := w.file(t, *old).RelativePath
			if c.busy {
				w.setSlot(t, 2, mediafiles.SlotDownloading, w.otherDownload(t, "downloading"))
			}
			before := w.slot(t, 2)
			size, dl := int64(2048), w.dlID
			if c.file != "" {
				size, dl = 4096, w.nextDownload(t, c.file, 4096)
			}
			w.setSlot(t, 1, mediafiles.SlotDownloading, dl)
			if c.cut {
				crashAt = func(stage string) error {
					if stage == "placed" {
						return os.ErrDeadlineExceeded
					}
					return nil
				}
				_, err := im.Import(ctx, dl, false, domain.System)
				crashAt = nil
				if err == nil {
					t.Fatal("no crash")
				}
			}
			imp, err := im.Import(ctx, dl, false, domain.System)
			if err != nil || imp.State != "done" {
				t.Fatalf("%v %+v", err, imp)
			}
			es, _, err := w.s.Events(ctx, database.EventFilter{Kinds: []string{"import_done"}})
			if err != nil || !slices.ContainsFunc(es, func(e domain.Event) bool { return e.Data["upgraded"] == true }) {
				t.Errorf("no import is told as an upgrade: %+v %v", es, err)
			}
			a, b := w.slot(t, 1), w.slot(t, 2)
			if a.FileID == nil || *a.FileID == *old || b.FileID == nil || *b.FileID != *a.FileID {
				t.Fatalf("S01E01 has file %v and S01E02 %v, want one new file for both", a.FileID, b.FileID)
			}
			if f := w.file(t, *a.FileID); f.RelativePath != rel || f.Size != size || !slices.Equal(f.SlotIDs, []int64{w.slots[1], w.slots[2]}) {
				t.Errorf("the new file is %+v, want %d bytes at %s for both", f, size, rel)
			}
			if fi, err := os.Stat(filepath.Join(w.lib, filepath.FromSlash(rel))); err != nil || fi.Size() != size {
				t.Errorf("on disk: %v %v, want %d bytes", fi, err, size)
			}
			f := w.file(t, *old)
			if fi, err := os.Stat(filepath.Join(w.lib, filepath.FromSlash(f.RelativePath))); f.State != "replaced" || err != nil || fi.Size() != 2048 {
				t.Errorf("the old copy is %s at %s: %v", f.State, f.RelativePath, err)
			}
			if c.busy {
				before.FileID, before.GoodEnough = b.FileID, b.GoodEnough
				if !reflect.DeepEqual(b, before) {
					t.Errorf("S01E02 changed from %+v to %+v", before, b)
				}
			} else if b.State != a.State {
				t.Errorf("S01E02 is %s, S01E01 %s", b.State, a.State)
			}
		})
	}
}

// A double that would take the name of a copy only the other episode still
// has is refused, and says so.
func TestDoubleDoesNotTakeTheNameOfThePartnersCopy(t *testing.T) {
	const double = "Copper.Valley.S01E01E02.2160p.WEB.H265-HOLYARRS.mkv"
	w := showSetup(t, []int{1}, double)
	ctx := context.Background()
	im := &Importer{Store: w.s}
	var err error
	if _, err = im.Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	single := w.nextDownload(t, "Copper.Valley.S01E01.2160p.WEB.H265-HOLYARRS.mkv", 4096)
	w.setSlot(t, 1, mediafiles.SlotDownloading, single)
	if _, err = im.Import(ctx, single, false, domain.System); err != nil {
		t.Fatal(err)
	}
	a, b := w.slot(t, 1), w.slot(t, 2)
	if a.FileID == nil || b.FileID == nil || *a.FileID == *b.FileID {
		t.Fatalf("S01E01 has file %v and S01E02 %v, want one each", a.FileID, b.FileID)
	}
	// The same bytes as the copy in place: this one would even be linked.
	w.setSlot(t, 1, mediafiles.SlotDownloading, w.dlID)
	imp, err := im.Import(ctx, w.dlID, false, domain.System)
	if err != nil || imp.State != "failed" {
		t.Fatalf("%v %+v", err, imp)
	}
	const why = "a file with the same name is already in the folder as the copy of S01E02; choose another release"
	if got := w.slot(t, 1); got.State != mediafiles.SlotNeedsADecision || *got.FileID != *a.FileID || got.LastReason == nil || !strings.HasSuffix(*got.LastReason, why) {
		t.Errorf("S01E01 is %+v, want a decision ending in %q", got, why)
	}
	if after := w.slot(t, 2); !reflect.DeepEqual(after, b) {
		t.Errorf("S01E02 changed from %+v to %+v", b, after)
	}
}

// What S01E02 does while the file is copied counts, not what it did before.
func TestPartnerThatChangesDuringTheCopy(t *testing.T) {
	const double = "Copper.Valley.S01E01E02.1080p.WEB.H264-HOLYARRS.mkv"
	during := func(t *testing.T, do func()) {
		crashAt = func(stage string) error {
			if stage == "placed" {
				do()
			}
			return nil
		}
		t.Cleanup(func() { crashAt = nil })
	}
	t.Run("starts to search", func(t *testing.T) {
		w := showSetup(t, []int{1}, double)
		during(t, func() { w.setSlot(t, 2, mediafiles.SlotSearching, 0) })
		if imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil || imp.State != "done" {
			t.Fatalf("%v %+v", err, imp)
		}
		a, b := w.slot(t, 1), w.slot(t, 2)
		if a.FileID == nil || b.FileID != nil || b.State != mediafiles.SlotSearching {
			t.Fatalf("S01E01 %+v, S01E02 %+v", a, b)
		}
		if f := w.file(t, *a.FileID); !slices.Equal(f.SlotIDs, []int64{w.slots[1]}) {
			t.Errorf("the file fills Slots %v, want S01E01 alone", f.SlotIDs)
		}
	})
	t.Run("gets the same name", func(t *testing.T) {
		w := showSetup(t, []int{1}, double)
		const rel = "Copper Valley (2025)/Season 1/Copper Valley - S01E01-E02 - The Mill + Flood 1080p WEB.mkv"
		during(t, func() {
			crashAt = nil
			if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
				id, err := database.Insert(tx, "files", &mediafiles.File{SlotIDs: []int64{w.slots[2]}, VersionID: w.vID, RelativePath: rel, Size: 2048,
					Languages: []string{}, MediaInfo: map[string]any{}, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}, domain.System)
				if err != nil {
					return err
				}
				_, err = tx.Exec("UPDATE slots SET state = 'in_library', file_id = ? WHERE id = ?", id, w.slots[2])
				return err
			}); err != nil {
				t.Error(err)
			}
		})
		im := &Importer{Store: w.s}
		if _, err := im.Import(context.Background(), w.dlID, false, domain.System); err == nil || err.Error() != "another episode's copy took the name "+rel+" while this file was placed" {
			t.Fatalf("the import that lost its name: %v", err)
		}
		imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
		if a := w.slot(t, 1); err != nil || imp.State != "failed" || a.State != mediafiles.SlotNeedsADecision || a.FileID != nil {
			t.Fatalf("the next try: %v %+v, S01E01 %+v", err, imp, a)
		}
	})
}

// slotMessages keeps the last state sent to open pages for each Slot.
type slotMessages map[int64]any

func (m slotMessages) Publish(topic string, data any) uint64 {
	if d, ok := data.(map[string]any); ok && topic == "slot" {
		m[d["id"].(int64)] = d["state"]
	}
	return 0
}

// setSlot puts an episode in a state, waiting for this download (0 for none).
func (w showWorld) setSlot(t *testing.T, n int, state mediafiles.SlotState, download int64) {
	t.Helper()
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = ?, active_download_id = NULLIF(?, 0) WHERE id = ?", state, download, w.slots[n])
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// nextDownload adds a finished download of one file, picked for S01E01.
func (w showWorld) nextDownload(t *testing.T, file string, size int) int64 {
	t.Helper()
	ctx := context.Background()
	var d domain.Download
	if err := database.Get(ctx, w.s.Read(), "downloads", w.dlID, &d); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(w.dl, "next")
	write(t, filepath.Join(dir, file), size)
	d.ID, d.ExternalID, d.SavePath, d.FilesSeen = 0, "next", dir, []domain.SeenFile{{Name: file, Size: int64(size)}}
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "downloads", &d, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return d.ID
}

// otherDownload adds a second download, in this state, for S01E02.
func (w showWorld) otherDownload(t *testing.T, state string) int64 {
	t.Helper()
	ctx := context.Background()
	var d domain.Download
	if err := database.Get(ctx, w.s.Read(), "downloads", w.dlID, &d); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := w.s.Write(ctx, func(tx *sql.Tx) (err error) {
		id, err = database.Insert(tx, "downloads", &domain.Download{DownloaderID: d.DownloaderID, SlotIDs: []int64{w.slots[2]}, ExternalID: "other",
			State: state, FilesSeen: []domain.SeenFile{}, SavePath: w.dl, StartedBy: domain.System}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}
