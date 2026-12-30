package downloads

import (
	"archive/zip"
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

const packedRel = "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS"

// bigEnough is a size at which an archive could hold a video, so the file
// list alone does not make it a fake.
const bigEnough = mediafiles.MinVideo + 1<<20

// zipOf packs files, by name and size, without compressing them.
func zipOf(t *testing.T, files map[string]int) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(bytes.Repeat([]byte("x"), files[name])); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// importsFor runs the real importer on every import m asks for, with the save
// folder and the Library in folders of the test, wired as the app wires it.
func importsFor(t *testing.T, w *world, m *Manager) (root string) {
	t.Helper()
	root = t.TempDir()
	letChange(t, m)
	w.exec(t, "UPDATE library_folders SET path = ?", t.TempDir())
	w.exec(t, `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('what_to_pick', 'import_size_floors', 'false', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')
		ON CONFLICT (grp, key) DO UPDATE SET value = excluded.value`)
	m.SavePath = root
	im := &importer.Importer{Store: w.s, SavePath: root}
	im.OnDownloadRejected = func(ctx context.Context, id int64) {
		if err := m.Discard(ctx, id); err != nil {
			t.Errorf("discard: %v", err)
		}
	}
	im.OnUnpacked = m.FailUnpacked
	m.OnFinished = func(ctx context.Context, id int64) {
		_, _ = im.Import(ctx, id, false, domain.System)
	}
	return root
}

// finishWith puts files in the save folder and has qBittorrent report the
// torrent finished with them.
func finishWith(t *testing.T, w *world, m *Manager, root string, files map[string][]byte) {
	t.Helper()
	var list []map[string]any
	for name, b := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		list = append(list, map[string]any{"name": name, "size": len(b), "progress": 1.0, "priority": 1})
	}
	w.fake.files[hash] = list
	w.fake.set(hash, map[string]any{"progress": 1.0, "state": "stalledUP", "save_path": root})
	if _, err := m.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// nothingUnpackedLeft fails when an unpack folder stayed beside the download.
func nothingUnpackedLeft(t *testing.T, root string) {
	t.Helper()
	for _, pat := range []string{".holyarrs-unpack-*", "*/.holyarrs-unpack-*"} {
		if left, _ := filepath.Glob(filepath.Join(root, pat)); len(left) > 0 {
			t.Fatalf("left behind: %v", left)
		}
	}
}

// An archive that holds only programs is as dangerous as the same programs
// loose in the torrent, and ends the same way.
func TestZipOfProgramsFailsTheDownload(t *testing.T) {
	for name, archive := range map[string]string{
		"one file":      packedRel + ".zip",
		"nested folder": packedRel + "/disc/setup/other show.zip",
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			root := importsFor(t, w, m)
			id := grabbed(t, w, m)
			finishWith(t, w, m, root, map[string][]byte{archive: zipOf(t, map[string]int{"app/setup.exe": bigEnough, "app/core.dll": 100, "app/readme.txt": 5})})
			wantFailedPath(t, w, id, "dangerous files: core.dll, setup.exe", true)
			nothingUnpackedLeft(t, root)
		})
	}
}

// The same season pack as a show: every episode it was sent for looks again.
func TestZipOfProgramsFailsASeasonPack(t *testing.T) {
	w, m, id, ids := packWorld(t)
	root := importsFor(t, w, m)
	m.Forget(w.download(t, id).DownloaderID) // it was opened before HolyArrs might change it
	w.exec(t, "UPDATE titles SET kind = 'show', name = 'Copper Valley'")
	w.exec(t, "UPDATE library_folders SET kind = 'show'")
	w.exec(t, "UPDATE items SET kind = 'episode', numbers = json_object('season', 3, 'episode', id)")
	w.exec(t, "UPDATE releases SET name = 'Copper.Valley.S03.REPACK.1080p.x265-LAB', size = 5304284774")
	finishWith(t, w, m, root, map[string][]byte{"Another.Show.S01.zip": zipOf(t, map[string]int{"setup.exe": bigEnough, "a.dll": 10})})
	d := w.download(t, id)
	if d.State != "failed" || d.StateReason == nil || *d.StateReason != "dangerous files: a.dll, setup.exe" {
		t.Fatalf("download %s %v", d.State, d.StateReason)
	}
	if got := slotStates(t, w, ids); !slices.Equal(got, []string{"failed", "failed", "failed"}) {
		t.Fatalf("slots %v", got)
	}
	if len(w.failedSlots) != len(ids) || len(w.fake.deleted) != 1 || w.fake.deleted[0] != hash+"|true" {
		t.Fatalf("searched again %v, deleted %v", w.failedSlots, w.fake.deleted)
	}
	if r := w.release(t); r.State != "turned_down" {
		t.Fatalf("release %s", r.State)
	}
	if n := countEvents(t, w, "download_failed", id); n != 1 {
		t.Fatalf("%d failure lines in History for one download", n)
	}
}

// Programs end a finished torrent at once whether they are loose or in an
// archive, also one that has not met the seeding goal of its Indexer or Downloader.
func TestProgramsEndASeedingTorrentLooseOrPacked(t *testing.T) {
	for name, files := range map[string]map[string][]byte{
		"loose":  {packedRel + "/setup.exe": []byte("x")},
		"packed": {packedRel + "/a.zip": zipOf(t, map[string]int{"setup.exe": bigEnough})},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			root := importsFor(t, w, m)
			w.exec(t, `UPDATE downloaders SET after_import = 'remove', seed_goal = '{"ratio":2}'`)
			id := grabbed(t, w, m)
			finishWith(t, w, m, root, files)
			wantFailedPath(t, w, id, "dangerous files: setup.exe", true)
		})
	}
}

// With Remove failed downloads off the download fails and stays in the Downloader.
func TestZipOfProgramsStaysWhenFailedOnesAreKept(t *testing.T) {
	w, m := setup(t)
	root := importsFor(t, w, m)
	w.setting(t, SettingRemoveFailed, "false")
	id := grabbed(t, w, m)
	finishWith(t, w, m, root, map[string][]byte{"a.zip": zipOf(t, map[string]int{"setup.exe": bigEnough})})
	wantFailedPath(t, w, id, "dangerous files: setup.exe", false)
	if len(w.fake.deleted) != 0 {
		t.Fatalf("deleted %v", w.fake.deleted)
	}
}

// A Usenet app unpacks what it fetched, but an archive inside the archive is left to HolyArrs.
func TestZipOfProgramsFailsAUsenetDownload(t *testing.T) {
	w, m := setup(t)
	root := importsFor(t, w, m)
	id := grabbed(t, w, m)
	w.exec(t, "UPDATE downloaders SET protocol = 'usenet'")
	finishWith(t, w, m, root, map[string][]byte{packedRel + "/a.zip": zipOf(t, map[string]int{"setup.exe": 100})})
	wantFailedPath(t, w, id, "dangerous files: setup.exe", true)
}

// Import again on a card from before this check ends the download too.
func TestImportAgainOnAZipOfPrograms(t *testing.T) {
	w, m := setup(t)
	root := importsFor(t, w, m)
	id := grabbed(t, w, m)
	importNow := m.OnFinished
	m.OnFinished = nil
	finishWith(t, w, m, root, map[string][]byte{"a.zip": zipOf(t, map[string]int{"setup.exe": bigEnough})})
	addImport(t, w, id, "failed", "[]")
	w.exec(t, "UPDATE slots SET state = 'needs_a_decision', last_reason = 'no file in the download matched this movie; match the files by hand'")
	m.OnFinished = importNow
	if err := m.ImportAgain(context.Background(), id, luis); err != nil {
		t.Fatal(err)
	}
	wantFailedPath(t, w, id, "dangerous files: setup.exe", true)
}

// Archives that hold media, may hold it, or hold no program keep their
// download and their Release.
func TestArchivesThatAreNotOnlyProgramsKeepTheDownload(t *testing.T) {
	for name, tc := range map[string]struct {
		held  map[string]int
		state mediafiles.SlotState
	}{
		"media beside a stray program":       {map[string]int{packedRel + ".mkv": bigEnough, "setup.exe": 100}, mediafiles.SlotInLibrary},
		"small media beside a stray program": {map[string]int{packedRel + ".mkv": 4096, "pad.bin": bigEnough, "setup.exe": 100}, mediafiles.SlotInLibrary},
		"a big archive inside":               {map[string]int{"inner.rar": bigEnough, "setup.exe": 100}, mediafiles.SlotNeedsADecision},
		"no program":                         {map[string]int{"book.pdf": bigEnough}, mediafiles.SlotNeedsADecision},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := setup(t)
			root := importsFor(t, w, m)
			id := grabbed(t, w, m)
			finishWith(t, w, m, root, map[string][]byte{packedRel + ".zip": zipOf(t, tc.held)})
			if d := w.download(t, id); d.State != "finished" {
				t.Fatalf("download %s %v", d.State, d.StateReason)
			}
			if sl := w.slot(t); sl.State != tc.state {
				t.Fatalf("slot %s %v, want %s", sl.State, sl.LastReason, tc.state)
			}
			if len(w.fake.deleted) != 0 || w.release(t).State == "turned_down" {
				t.Fatalf("deleted %v, release %s", w.fake.deleted, w.release(t).State)
			}
		})
	}
}
