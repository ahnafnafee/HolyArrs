package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Files named by the numbers of the app a show was moved from. One that is the
// episode is placed. One that is half of it, belongs to an episode this
// download is not for, or competes with a file by our number may be the only
// copy of something: it is left alone and holds the download, so no cleanup
// removes it.
func TestImportByTheOldAppsNumbers(t *testing.T) {
	file := func(n string) string { return "Copper.Valley.S01" + n + ".1080p.WEB.H264-HOLYARRS.mkv" }
	for _, c := range []struct {
		name, alias string // of S01E04
		asked       []int
		files       []string
		placed      []string
		held        string
	}{
		{"another number", `{"season":1,"episode":8}`, []int{3, 4}, []string{ep(3), file("E08")}, []string{ep(3), file("E08")}, ""},
		{"both parts in one file", `{"season":1,"episode":8,"through":9}`, []int{3, 4}, []string{ep(3), file("E08E09")}, []string{ep(3), file("E08E09")}, ""},
		{"second half", `{"season":1,"episode":4,"through":5}`, []int{3, 4}, []string{ep(3), ep(4), file("E05")}, []string{ep(3), ep(4)}, file("E05")},
		{"both parts beside a file we have", `{"season":1,"episode":4,"through":5}`, []int{3}, []string{ep(3), file("E04E05")}, []string{ep(3)}, ""},
		{"an episode not asked for", `{"season":1,"episode":8}`, []int{3}, []string{ep(3), file("E08")}, []string{ep(3)}, file("E08")},
		{"beside our own number", `{"season":1,"episode":8}`, []int{3, 4}, []string{ep(3), ep(4), file("E08")}, []string{ep(3), ep(4)}, file("E08")},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := showSetup(t, c.asked, c.files...)
			ctx := context.Background()
			if err := w.s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec(`UPDATE items SET numbers = json_set(numbers, '$.alias', json(?)) WHERE json_extract(numbers, '$.episode') = 4`, c.alias)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			imp, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			placed := map[string]bool{}
			for _, st := range imp.Plan {
				placed[filepath.Base(st.SourceFile)] = st.Method == "hardlink"
			}
			n := 0
			for _, on := range placed {
				if on {
					n++
				}
			}
			for _, f := range c.placed {
				if !placed[f] || n != len(c.placed) {
					t.Fatalf("placed %v, want %v", placed, c.placed)
				}
			}
			left, err := mediafiles.UnmatchedWaiting(ctx, w.s.Read(), []int64{w.dlID})
			if err != nil {
				t.Fatal(err)
			}
			if got := left[w.dlID]; c.held == "" && len(got) > 0 || c.held != "" && (len(got) != 1 || got[0] != c.held) {
				t.Fatalf("held for a person %v, want %q", got, c.held)
			}
		})
	}
}

// A pack imported in steps. A file one step placed by the older app's number
// waits for nobody in the next, so the download can be cleaned up. Another
// file for the same episode under the other number may be another episode:
// it holds the download, whichever of the two came first.
func TestAliasedFilesOfAPackInSteps(t *testing.T) {
	aliased := "Copper.Valley.S01E08.1080p.WEB.H264-HOLYARRS.mkv"
	for _, c := range []struct {
		name  string
		files [4]string
		first int // the file that is finished first
		held  string
	}{
		{"placed before", [4]string{ep(1), ep(2), ep(3), aliased}, 4, ""},
		{"our number first", [4]string{ep(1), ep(2), aliased, ep(4)}, 4, aliased},
		{"the other number first", [4]string{ep(1), ep(2), ep(4), aliased}, 4, ep(4)},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := showSetup(t, []int{1, 2, 4}, c.files[:]...)
			ctx := context.Background()
			step := func(state string, progress map[int]float64) {
				earlyDownload(t, w, state, progress)
				var seen []domain.SeenFile
				old := time.Now().Add(-2 * earlyQuiet)
				for i, f := range c.files {
					seen = append(seen, domain.SeenFile{Name: packName + "/" + f, Size: 2048, Progress: progress[i+1], Priority: 1})
					_ = os.Chtimes(filepath.Join(w.dl, packName, f), old, old)
				}
				list, _ := json.Marshal(seen)
				if err := w.s.Write(ctx, func(tx *sql.Tx) error {
					if _, err := tx.Exec("UPDATE downloads SET files_seen = ? WHERE id = ?", string(list), w.dlID); err != nil {
						return err
					}
					_, err := tx.Exec(`UPDATE items SET numbers = json_set(numbers, '$.alias', json('{"season":1,"episode":8}')) WHERE json_extract(numbers, '$.episode') = 4`)
					return err
				}); err != nil {
					t.Fatal(err)
				}
				if _, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			step("downloading", map[int]float64{c.first: 1})
			if !isPlaced(w.slot(t, 4)) {
				t.Fatalf("E04 not placed in the first step: %+v", w.slot(t, 4))
			}
			step("finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
			left, err := mediafiles.UnmatchedWaiting(ctx, w.s.Read(), []int64{w.dlID})
			if err != nil {
				t.Fatal(err)
			}
			if got := left[w.dlID]; c.held == "" && len(got) > 0 || c.held != "" && (len(got) != 1 || got[0] != c.held) {
				t.Fatalf("held %v, want %q", got, c.held)
			}
		})
	}
}

// A file named by our own number holds nothing when no file by the older
// app's number is about: another download took its episode over, or an import
// before refused it.
func TestOurOwnNumberAloneHoldsNothing(t *testing.T) {
	alias := mediafiles.EpisodeAlias{Season: 1, Episode: 18, Through: 19}
	target := ShowTarget{Show: mediafiles.TitleRef{ID: 1, Name: "Copper Valley", Kind: "show"}, Order: mediafiles.OrderAired, ReleaseName: packName, LibraryPath: t.TempDir(),
		Episodes: []Episode{
			{Ref: mediafiles.EpisodeRef{ItemID: 3, Season: 1, Episode: 3}, SlotID: 3, asked: true, Wanted: true},
			{Ref: mediafiles.EpisodeRef{ItemID: 4, Season: 1, Episode: 4, Alias: alias}, SlotID: 4, asked: true},
		}}
	for _, st := range PlanEpisodes([]Candidate{{Path: "/dl/" + ep(3), Size: 1 << 30}, {Path: "/dl/" + ep(4), Size: 1 << 30}}, target) {
		if st.Unmatched {
			t.Errorf("%s holds the download: %v", st.SourceFile, st.Why)
		}
	}
}
