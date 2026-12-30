package downloads

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// wantKept fails when anything happened to the download, its files or its Slots' search.
func wantKept(t *testing.T, w *world, id int64, root string, files ...string) {
	t.Helper()
	if d := w.download(t, id); d.State != "finished" {
		t.Fatalf("download %s %v", d.State, d.StateReason)
	}
	if len(w.fake.deleted) != 0 || len(w.failedSlots) != 0 {
		t.Fatalf("deleted %v, searched again %v", w.fake.deleted, w.failedSlots)
	}
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f))); err != nil {
			t.Fatal(err)
		}
	}
	nothingUnpackedLeft(t, root)
}

// A torrent somebody added in the Downloader, taken in because it matched a
// title, stays there whatever its archive holds, and nothing is searched.
func TestOutsideTorrentOfProgramsIsLeftAlone(t *testing.T) {
	w, m, _ := outsideWorld(t, "holyarrs")
	root := importsFor(t, w, m)
	autoImportOn(t, w)
	finishWith(t, w, m, root, map[string][]byte{"a.zip": zipOf(t, map[string]int{"setup.exe": bigEnough})})
	if n := downloadCount(t, w); n != 1 {
		t.Fatalf("%d downloads taken in", n)
	}
	var id int64
	if err := w.s.Read().QueryRow("SELECT id FROM downloads WHERE release_id IS NULL").Scan(&id); err != nil {
		t.Fatal(err)
	}
	wantKept(t, w, id, root, "a.zip")
	if sl := w.slot(t); sl.State != mediafiles.SlotNeedsADecision {
		t.Fatalf("slot %s %v", sl.State, sl.LastReason)
	}
}

// The same when its Release was picked while qBittorrent already held the
// torrent in a category of its owner.
func TestPickedOutsideTorrentOfProgramsIsLeftAlone(t *testing.T) {
	w, m := setup(t)
	root := importsFor(t, w, m)
	w.outsideTorrent("other", "downloading", 0.4)
	id := w.adoptOutside(t, m)
	finishWith(t, w, m, root, map[string][]byte{"a.zip": zipOf(t, map[string]int{"setup.exe": bigEnough})})
	wantKept(t, w, id, root, "a.zip")
	if sl := w.slot(t); sl.State != mediafiles.SlotNeedsADecision {
		t.Fatalf("slot %s %v", sl.State, sl.LastReason)
	}
}

// When qBittorrent cannot be asked where it held the torrent, it stays too.
func TestTorrentThatCannotBeAskedAboutIsLeftAlone(t *testing.T) {
	w, m := setup(t)
	root := importsFor(t, w, m)
	w.outsideTorrent("other", "downloading", 0.4)
	id := w.adoptOutside(t, m)
	importNow := m.OnFinished
	m.OnFinished = func(ctx context.Context, id int64) {
		w.fake.drop(hash) // it no longer answers for this torrent
		importNow(ctx, id)
	}
	finishWith(t, w, m, root, map[string][]byte{"a.zip": zipOf(t, map[string]int{"setup.exe": bigEnough})})
	wantKept(t, w, id, root, "a.zip")
	if sl := w.slot(t); sl.State != mediafiles.SlotNeedsADecision {
		t.Fatalf("slot %s %v", sl.State, sl.LastReason)
	}
}

// Files beside the archive and files from it count together.
func TestLooseAndUnpackedFilesCountTogether(t *testing.T) {
	const part = mediafiles.MinVideo * 3 / 4
	for name, tc := range map[string]struct {
		loose, packed int
		kept          bool
	}{
		"together enough": {part, part, true},
		"loose alone":     {part, 100, false},
		"packed alone":    {100, part, false},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			root := importsFor(t, w, m)
			id := grabbed(t, w, m)
			finishWith(t, w, m, root, map[string][]byte{"film.xyz": make([]byte, tc.loose),
				"a.zip": zipOf(t, map[string]int{"setup.exe": bigEnough, "rest.xyz": tc.packed})})
			if tc.kept {
				wantKept(t, w, id, root, "a.zip", "film.xyz")
			} else {
				wantFailedPath(t, w, id, "dangerous files: setup.exe", true)
			}
		})
	}
}

// What came out of the archive beside a program is kept when it could be the
// video under a name not known here, a part of one, or a video called a sample.
func TestUnpackedFilesThatMayBeTheVideoKeepTheDownload(t *testing.T) {
	const half = mediafiles.MinVideo/2 + 1
	for name, held := range map[string]map[string]int{
		"zipx":              {"film.zipx": bigEnough},
		"cab":               {"film.cab": bigEnough},
		"ace":               {"film.ace": bigEnough},
		"split zip":         {"film.z01": half, "film.z02": half},
		"split video":       {"film.mkv.001": half, "film.mkv.002": half},
		"disc image":        {"film.bin": bigEnough, "film.cue": 90},
		"unknown extension": {"film.xyz": bigEnough},
		"called a sample":   {"Free.Sample.2012.1080p.WEB.H264-LAB.mkv": bigEnough},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			root := importsFor(t, w, m)
			id := grabbed(t, w, m)
			held["setup.exe"] = 100
			finishWith(t, w, m, root, map[string][]byte{"a.zip": zipOf(t, held)})
			wantKept(t, w, id, root, "a.zip")
			if w.release(t).State == "turned_down" {
				t.Fatal("the Release was turned down")
			}
		})
	}
}

// A download that already gave the Library a file is not removed by a later import.
func TestZipOfProgramsStaysOnceAFileWasPlaced(t *testing.T) {
	for name, imp := range map[string][2]string{
		"an import done":           {"done", "[]"},
		"a file placed, then none": {"failed", `[{"outcome":"placed"}]`},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			root := importsFor(t, w, m)
			id := grabbed(t, w, m)
			addImport(t, w, id, imp[0], imp[1])
			finishWith(t, w, m, root, map[string][]byte{"a.zip": zipOf(t, map[string]int{"setup.exe": bigEnough})})
			wantKept(t, w, id, root, "a.zip")
		})
	}
}

// Import again on a season pack ends it only when every episode took part: one
// that waits on a card for another reason still needs the files.
func TestImportAgainOnASeasonPackOfPrograms(t *testing.T) {
	const noMatch = "no file in the download matched an episode; match the files by hand"
	for name, tc := range map[string]struct {
		last string
		also string // run on the last episode's Slot
		want []string
	}{
		"every card":         {noMatch, "", []string{"failed", "failed", "failed"}},
		"one waits for more": {"a person has to choose", "", []string{"needs_a_decision", "needs_a_decision", "needs_a_decision"}},
		"one let go":         {noMatch, "UPDATE slots SET active_download_id = NULL WHERE id = ?", []string{"needs_a_decision", "needs_a_decision", "needs_a_decision"}},
	} {
		t.Run(name, func(t *testing.T) {
			w, m, id, ids := packWorld(t)
			root := importsFor(t, w, m)
			m.Forget(w.download(t, id).DownloaderID) // it was opened before HolyArrs might change it
			w.exec(t, "UPDATE titles SET kind = 'show', name = 'Copper Valley'")
			w.exec(t, "UPDATE library_folders SET kind = 'show'")
			w.exec(t, "UPDATE items SET kind = 'episode', numbers = json_object('season', 3, 'episode', id)")
			importNow := m.OnFinished
			m.OnFinished = nil
			finishWith(t, w, m, root, map[string][]byte{"a.zip": zipOf(t, map[string]int{"setup.exe": bigEnough})})
			addImport(t, w, id, "failed", "[]")
			w.exec(t, "UPDATE slots SET state = 'needs_a_decision', last_reason = ?", noMatch)
			w.exec(t, "UPDATE slots SET last_reason = ? WHERE id = ?", tc.last, ids[2])
			if tc.also != "" {
				w.exec(t, tc.also, ids[2])
			}
			m.OnFinished = importNow
			if err := m.ImportAgain(context.Background(), id, luis); err != nil {
				t.Fatal(err)
			}
			if got := slotStates(t, w, ids); !slices.Equal(got, tc.want) {
				t.Fatalf("slots %v, want %v", got, tc.want)
			}
			if tc.want[0] != "failed" {
				wantKept(t, w, id, root, "a.zip")
			} else if d := w.download(t, id); d.State != "failed" || !slices.Equal(w.fake.deleted, []string{hash + "|true"}) {
				t.Fatalf("download %s, deleted %v", d.State, w.fake.deleted)
			}
		})
	}
}

// A program folder can hold a hundred files: the reason names the first ones,
// for loose programs and packed ones alike.
func TestReasonNamesTheFirstPrograms(t *testing.T) {
	var files []File
	for i := range 125 {
		files = append(files, File{Name: fmt.Sprintf("app/lib%03d.dll", i)})
	}
	if got := fakeReason(files, "torrent"); got != "dangerous files: lib000.dll, lib001.dll, lib002.dll, lib003.dll, lib004.dll and 120 more" {
		t.Fatal(got)
	}
	if got := fakeReason(files[:5], "torrent"); got != "dangerous files: lib000.dll, lib001.dll, lib002.dll, lib003.dll, lib004.dll" {
		t.Fatal(got)
	}
}
