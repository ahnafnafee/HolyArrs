package importer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// earlyDownload makes the lab download a torrent of four episodes qBittorrent
// is still fetching: progress[n] is episode n's file progress, and the whole
// download is not finished.
func earlyDownload(t *testing.T, w showWorld, state string, progress map[int]float64) {
	t.Helper()
	var seen []domain.SeenFile
	for n := 1; n <= 4; n++ {
		seen = append(seen, domain.SeenFile{Name: packName + "/" + ep(n), Size: 2048, Progress: progress[n], Priority: 1})
	}
	a, _ := json.Marshal(seen)
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		// A download that finishes now; the imports before ran while it came.
		var done any
		if state == "finished" {
			done = time.Now().UTC().Format(time.RFC3339Nano)
		}
		if _, err := tx.Exec("INSERT OR REPLACE INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('links', ?, 'true', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')", SettingPackEpisodes); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE downloads SET files_seen = ?, state = ?, progress = 0.5, finished_at = ? WHERE id = ?", string(a), state, done, w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// The files were written a while ago.
	old := time.Now().Add(-2 * earlyQuiet)
	for n := 1; n <= 4; n++ {
		_ = os.Chtimes(filepath.Join(w.dl, packName, ep(n)), old, old)
	}
}

// isPlaced says a Slot got its file from an import (a Slot kept up to date
// below the good-enough mark is then better_wanted, not in_library).
func isPlaced(sl mediafiles.Slot) bool {
	return sl.FileID != nil && (sl.State == mediafiles.SlotInLibrary || sl.State == mediafiles.SlotBetterWanted)
}

func importCount(t *testing.T, w showWorld) (n int) {
	t.Helper()
	if err := w.s.Read().QueryRow("SELECT COUNT(*) FROM imports WHERE download_id = ?", w.dlID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestEarlyImportPlacesOnlyTheFinishedEpisodes(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1, 2: 0.4, 3: 1, 4: 0})
	var again []int64
	im := &Importer{Store: w.s, OnRejected: func(_ context.Context, id int64) { again = append(again, id) }}
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("import %+v %v", imp, err)
	}
	for _, n := range []int{1, 3} {
		if sl := w.slot(t, n); !isPlaced(sl) {
			t.Fatalf("E%d not placed: %+v", n, sl)
		}
	}
	for _, n := range []int{2, 4} {
		if sl := w.slot(t, n); sl.State != mediafiles.SlotDownloading || sl.FileID != nil {
			t.Fatalf("E%d should still download: %+v", n, sl)
		}
	}
	var state string
	_ = w.s.Read().QueryRow("SELECT state FROM downloads WHERE id = ?", w.dlID).Scan(&state)
	if state != "downloading" || w.release(t).State == "turned_down" || len(again) != 0 {
		t.Fatalf("download %s, release %s, searched again %v", state, w.release(t).State, again)
	}
}

func TestEarlyImportWaitsWhenNoEpisodeIsFinished(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 0.9, 2: 0.4})
	_, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if !errors.Is(err, ErrPackWaiting) {
		t.Fatalf("err %v", err)
	}
	if n := importCount(t, w); n != 0 {
		t.Fatalf("%d imports written for nothing", n)
	}
	for n := 1; n <= 4; n++ {
		if sl := w.slot(t, n); sl.State != mediafiles.SlotDownloading {
			t.Fatalf("E%d: %+v", n, sl)
		}
	}
}

func TestEarlyImportNeverPlacesAnEpisodeTwice(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	cleared := 0
	im := &Importer{Store: w.s, OnImported: func(context.Context, int64) { cleared++ }}
	if _, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	first := *w.slot(t, 1).FileID
	// The same files again: E01 is placed, the rest still comes.
	if _, err := im.Import(context.Background(), w.dlID, false, domain.System); !errors.Is(err, ErrPackWaiting) {
		t.Fatalf("second import: %v", err)
	}
	// E02 finishes: only E02 is placed.
	earlyDownload(t, w, "downloading", map[int]float64{1: 1, 2: 1})
	if _, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if got := *w.slot(t, 1).FileID; got != first {
		t.Fatalf("E01 placed again: file %d then %d", first, got)
	}
	if sl := w.slot(t, 2); !isPlaced(sl) {
		t.Fatalf("E02: %+v", sl)
	}
	// The whole torrent ends: the last two are placed, the first two stay.
	earlyDownload(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("final import %+v %v", imp, err)
	}
	for n := 1; n <= 4; n++ {
		if sl := w.slot(t, n); !isPlaced(sl) {
			t.Fatalf("E%d: %+v", n, sl)
		}
	}
	if got := *w.slot(t, 1).FileID; got != first {
		t.Fatalf("E01 placed again by the final import: file %d then %d", first, got)
	}
	// Asked again once everything is in: nothing to do, and no failure.
	cleared = 0
	if _, err := im.Import(context.Background(), w.dlID, false, domain.System); !errors.Is(err, ErrAllImported) {
		t.Fatalf("import with nothing left: %v", err)
	}
	if cleared != 1 {
		t.Fatalf("after-import hook ran %d times", cleared)
	}
}

func TestEarlyImportAfterEverySlotIsPlacedJustWaits(t *testing.T) {
	w := showSetup(t, []int{1, 2}, ep(1), ep(2))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
	im := &Importer{Store: w.s}
	if _, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	// Both Slots are in the Library while the client still says downloading:
	// asking again waits, it is no failure.
	if _, err := im.Import(context.Background(), w.dlID, false, domain.System); !errors.Is(err, ErrPackWaiting) {
		t.Fatalf("err %v", err)
	}
}

func TestEarlyImportWaitsForAPluginCheck(t *testing.T) {
	for name, on := range map[string]func() bool{"unknown": nil, "a plugin looks": func() bool { return true }} {
		t.Run(name, func(t *testing.T) {
			w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
			earlyDownload(t, w, "downloading", map[int]float64{1: 1})
			im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer { return CheckAnswer{Answer: CheckReject} }, CheckOn: on}
			if _, err := im.Import(context.Background(), w.dlID, false, domain.System); !errors.Is(err, ErrPackWaiting) {
				t.Fatalf("err %v", err)
			}
			if sl := w.slot(t, 1); sl.State != mediafiles.SlotDownloading || sl.FileID != nil {
				t.Fatalf("E01: %+v", sl)
			}
		})
	}
}

// The app always wires a check, which passes when no plugin checks imports:
// then nothing waits for one.
func TestEarlyImportGoesOnWhenNoPluginLooks(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	asked := 0
	im := &Importer{Store: w.s, CheckOn: func() bool { return false },
		Check: func(context.Context, CheckAsk) CheckAnswer { asked++; return CheckAnswer{Answer: CheckPass} }}
	if imp, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil || imp.State != "done" {
		t.Fatalf("import %+v %v", imp, err)
	}
	if sl := w.slot(t, 1); !isPlaced(sl) || asked != 0 {
		t.Fatalf("E01 %+v, check asked %d times", sl, asked)
	}
	if sl := w.slot(t, 2); sl.State != mediafiles.SlotDownloading {
		t.Fatalf("E02: %+v", sl)
	}
}

// qBittorrent keeps the torrent in its folder for incomplete torrents until
// it is done: a finished episode is not in the save folder yet, so it waits.
func TestEarlyImportWaitsForFilesStillInTheTempFolder(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	if err := os.Rename(filepath.Join(w.dl, packName), filepath.Join(t.TempDir(), packName)); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); !errors.Is(err, ErrPackWaiting) {
		t.Fatalf("err %v", err)
	}
	if sl := w.slot(t, 1); sl.State != mediafiles.SlotDownloading || sl.FileID != nil || importCount(t, w) != 0 {
		t.Fatalf("E01 %+v, %d imports", sl, importCount(t, w))
	}
}

func TestEarlyImportOffWithTheSetting(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT OR REPLACE INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('links', ?, 'false', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')", SettingPackEpisodes)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err == nil || !strings.Contains(err.Error(), "is downloading, not finished") {
		t.Fatalf("err %v", err)
	}
	if sl := w.slot(t, 1); sl.State != mediafiles.SlotDownloading || sl.FileID != nil {
		t.Fatalf("E01: %+v", sl)
	}
}

// A stalled torrent's Slots are stalled: nothing is placed, and asking is
// no failure.
func TestEarlyImportOfAStalledPackWaits(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "stalled", map[int]float64{1: 1})
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'stalled' WHERE active_download_id = ?", w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); !errors.Is(err, ErrPackWaiting) {
		t.Fatalf("err %v", err)
	}
}

// The import asked for when the torrent finished is dropped while an early
// import still runs; if that one read the download before it finished, the
// rest of the Slots are queued again by the stranded-imports pass.
func TestEarlyImportLeftoversAreQueuedAgain(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	im := &Importer{Store: w.s}
	if _, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	earlyDownload(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
	var queued []int64
	if _, err := im.RequeueStranded(context.Background(), func(_ context.Context, id int64) { queued = append(queued, id) }); err != nil {
		t.Fatal(err)
	}
	if len(queued) != 1 || queued[0] != w.dlID {
		t.Fatalf("queued %v", queued)
	}
	if imp, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil || imp.State != "done" {
		t.Fatalf("final import %+v %v", imp, err)
	}
	for n := 1; n <= 4; n++ {
		if sl := w.slot(t, n); !isPlaced(sl) {
			t.Fatalf("E%d: %+v", n, sl)
		}
	}
	queued = nil
	if _, err := im.RequeueStranded(context.Background(), func(_ context.Context, id int64) { queued = append(queued, id) }); err != nil || len(queued) != 0 {
		t.Fatalf("queued again %v %v", queued, err)
	}
}

// A pack placed whole once it finished had no early import: asking again
// fails as it always did, and the after-import step does not run again.
func TestWholeImportedPackIsNoEarlyImport(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET finished_at = ? WHERE id = ?", time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano), w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	cleared := 0
	im := &Importer{Store: w.s, OnImported: func(context.Context, int64) { cleared++ }}
	if imp, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil || imp.State != "done" {
		t.Fatalf("import %+v %v", imp, err)
	}
	cleared = 0
	_, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err == nil || errors.Is(err, ErrAllImported) || cleared != 0 {
		t.Fatalf("err %v, after-import ran %d times", err, cleared)
	}
}

func TestDownloadingAnotherClientsPackIsNotImportedEarly(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloaders SET adapter = 'deluge'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err == nil || errors.Is(err, ErrPackWaiting) {
		t.Fatalf("err %v", err)
	}
}

func libSubs(t *testing.T, w showWorld) map[string][]byte {
	out := map[string][]byte{}
	_ = filepath.Walk(w.lib, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() && strings.HasSuffix(p, ".srt") {
			b, _ := os.ReadFile(p)
			out[filepath.Base(p)] = b
		}
		return nil
	})
	return out
}

func earlySubs(t *testing.T, copyMode, there bool) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	ctx := context.Background()
	if _, err := SaveSideFiles(ctx, w.s, SideFiles{On: true, Types: []string{"srt"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	srt := filepath.Join(w.dl, packName, strings.TrimSuffix(ep(1), ".mkv")+".en.srt")
	full := []byte("1\n00:00:01,000 --> 00:00:02,000\nthe real line\n")
	if there {
		_ = os.WriteFile(srt, make([]byte, len(full)), 0o644) // preallocated, not fetched yet
	}
	past := time.Now().Add(-2 * earlyQuiet)
	_ = os.Chtimes(srt, past, past)
	im := &Importer{Store: w.s}
	if copyMode {
		im.Ops.Link = func(string, string) error { return errors.New("cross-device link") }
	}
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if there { // qBittorrent writes into the same file
		f, _ := os.OpenFile(srt, os.O_WRONLY, 0)
		_, _ = f.Write(full)
		_ = f.Close()
	} else {
		_ = os.WriteFile(srt, full, 0o644)
	}
	earlyDownload(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
	if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	got := libSubs(t, w)
	for n, b := range got {
		if !bytes.Equal(b, full) {
			t.Errorf("subtitle %s in the Library is not the finished one: %q", n, b)
		}
	}
	if len(got) == 0 {
		t.Error("the subtitle never reached the Library")
	}
}

func TestEarlySubtitleUnfinishedCopy(t *testing.T)     { earlySubs(t, true, true) }
func TestEarlySubtitleUnfinishedHardlink(t *testing.T) { earlySubs(t, false, true) }
func TestEarlySubtitleArrivesLater(t *testing.T)       { earlySubs(t, false, false) }

// Control: the pack imported whole, as 1.3.32 does.
func TestEarlySubtitleWholeImportControl(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	ctx := context.Background()
	_, _ = SaveSideFiles(ctx, w.s, SideFiles{On: true, Types: []string{"srt"}}, domain.System)
	_ = os.WriteFile(filepath.Join(w.dl, packName, strings.TrimSuffix(ep(1), ".mkv")+".en.srt"), []byte("x"), 0o644)
	if _, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if len(libSubs(t, w)) != 1 {
		t.Fatal("control: no subtitle")
	}
}

// Between the end of the torrent and the last import, nothing may call the
// download settled: remove after seeding deletes its files then.
func TestEarlyNotSettledWithEpisodesLeft(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	ctx := context.Background()
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	if _, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	earlyDownload(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
	ids := []int64{w.slots[1], w.slots[2], w.slots[3], w.slots[4]}
	ok, err := mediafiles.ImportSettled(ctx, w.s.Read(), w.dlID, ids)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatalf("settled while E02 is %s with no file", w.slot(t, 2).State)
	}
}

// The client says the file is done but its last blocks are not on disk yet.
func TestEarlyShortFileMakesNoCard(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	ctx := context.Background()
	p := filepath.Join(w.dl, packName, ep(1))
	whole, _ := os.ReadFile(p)
	_ = os.WriteFile(p, whole[:1024], 0o644)
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	im := &Importer{Store: w.s}
	_, err := im.Import(ctx, w.dlID, false, domain.System)
	sl := w.slot(t, 1)
	if !errors.Is(err, ErrPackWaiting) || sl.State != mediafiles.SlotDownloading {
		t.Fatalf("a file still being written: %v, %s", err, sl.State)
	}
	_ = os.WriteFile(p, whole, 0o644)
	earlyDownload(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
	if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil || !isPlaced(w.slot(t, 1)) {
		t.Fatalf("after the whole torrent: %v %s", err, w.slot(t, 1).State)
	}
}

// One finished file of several is not a download with a single video.
func TestEarlyMultiEpisodeReleaseKeepsFileName(t *testing.T) {
	run := func(t *testing.T, early bool) string {
		w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
		_ = w.s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE releases SET name = 'Copper.Valley.S01E01-E04.1080p.WEB.H264-HOLYARRS'")
			return err
		})
		if early {
			earlyDownload(t, w, "downloading", map[int]float64{1: 1})
		}
		if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
			t.Fatal(err)
		}
		return *w.file(t, *w.slot(t, 1).FileID).ReleaseName
	}
	whole, early := run(t, false), run(t, true)
	if whole != early {
		t.Fatalf("E01 is recorded as %q early, %q when imported whole", early, whole)
	}
}

// A refused first episode must not take the pack down, and the rest still lands.
func TestEarlyRefusedFirstEpisode(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	ctx := context.Background()
	bad := strings.Replace(ep(1), "1080p", "480p", 1)
	_ = os.Rename(filepath.Join(w.dl, packName, ep(1)), filepath.Join(w.dl, packName, bad))
	set := func(state string, p float64) {
		earlyDownload(t, w, state, map[int]float64{1: 1, 2: p, 3: p, 4: p})
		_ = w.s.Write(ctx, func(tx *sql.Tx) error {
			var raw string
			_ = tx.QueryRow("SELECT files_seen FROM downloads WHERE id = ?", w.dlID).Scan(&raw)
			var fs []domain.SeenFile
			_ = json.Unmarshal([]byte(raw), &fs)
			fs[0].Name = packName + "/" + bad
			b, _ := json.Marshal(fs)
			_, err := tx.Exec("UPDATE downloads SET files_seen = ? WHERE id = ?", string(b), w.dlID)
			return err
		})
	}
	set("downloading", 0.1)
	past := time.Now().Add(-2 * earlyQuiet)
	_ = os.Chtimes(filepath.Join(w.dl, packName, bad), past, past)
	im := &Importer{Store: w.s}
	if imp, err := im.Import(ctx, w.dlID, false, domain.System); err != nil || imp.State != "rejected" {
		t.Fatalf("E01 is worse than the release says: %+v %v", imp, err)
	}
	set("finished", 1)
	_, err := im.Import(ctx, w.dlID, false, domain.System)
	for n := 2; n <= 4; n++ {
		if !isPlaced(w.slot(t, n)) {
			t.Errorf("E%d %s, %v", n, w.slot(t, n).State, err)
		}
	}
}

// A finished file written to a moment ago may miss its last blocks.
func TestEarlyImportLeavesAFreshlyWrittenFile(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	now := time.Now()
	_ = os.Chtimes(filepath.Join(w.dl, packName, ep(1)), now, now)
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); !errors.Is(err, ErrPackWaiting) {
		t.Fatalf("err %v", err)
	}
}

// The first finished file has no episode number in its name: it must wait,
// not be taken for the only file of a release that names several episodes.
func TestEarlyImportNeverGuessesAnUnnamedFile(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	past := time.Now().Add(-2 * earlyQuiet)
	odd := filepath.Join(w.dl, packName, "a8f3c1.mkv")
	_ = os.Rename(filepath.Join(w.dl, packName, ep(1)), odd)
	_ = os.Chtimes(odd, past, past)
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE releases SET name = 'Copper.Valley.S01E01-E04.1080p.WEB.H264-HOLYARRS'"); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE downloads SET files_seen = replace(files_seen, ?, 'a8f3c1.mkv')", ep(1))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); !errors.Is(err, ErrPackWaiting) {
		t.Fatalf("err %v", err)
	}
	for n := 1; n <= 4; n++ {
		if sl := w.slot(t, n); sl.FileID != nil {
			t.Fatalf("E%d got the unnamed file", n)
		}
	}
}

// Nothing changes for anyone who never turned it on.
func TestEarlyImportIsOffUntilTurnedOn(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	_ = w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM settings WHERE key = ?", SettingPackEpisodes)
		return err
	})
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err == nil || !strings.Contains(err.Error(), "not finished") {
		t.Fatalf("err %v", err)
	}
}

// A making-of finishes before the bigger episode it is named after: it waits.
func TestEarlyImportWaitsForTheBiggerFileOfAnEpisode(t *testing.T) {
	d := domain.Download{FilesSeen: []domain.SeenFile{
		{Name: "P/Show.S01E01.Making.Of.mkv", Size: 100, Progress: 1, Priority: 1},
		{Name: "P/Show.S01E01.mkv", Size: 900, Progress: 0.5, Priority: 1},
		{Name: "P/Show.S01E02.mkv", Size: 900, Progress: 1, Priority: 1},
	}}
	if got := earlyReady(d); len(got) != 1 || got[0].Name != "P/Show.S01E02.mkv" {
		t.Fatalf("ready %+v", got)
	}
	d.FilesSeen[1].Progress = 1
	if got := earlyReady(d); len(got) != 3 {
		t.Fatalf("ready %+v", got)
	}
}

// The download is paused between the two times the import reads it.
func TestEarlyImportStopsWhenTheDownloadChangesUnderIt(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	showImportEntered = func(int64) {
		_ = w.s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE downloads SET state = 'paused' WHERE id = ?", w.dlID)
			return err
		})
	}
	t.Cleanup(func() { showImportEntered = nil })
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); !errors.Is(err, ErrPackWaiting) {
		t.Fatalf("err %v", err)
	}
	for n := 1; n <= 4; n++ {
		if sl := w.slot(t, n); sl.FileID != nil {
			t.Fatalf("E%d imported unfinished", n)
		}
	}
}

// The torrent finishes while an early import is at work, so that import is
// written after the end: the rest is still picked up.
func TestEarlyImportLeftoversOfAnImportThatRanOverTheEnd(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	im := &Importer{Store: w.s}
	if _, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	earlyDownload(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET finished_at = ? WHERE id = ?", time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var queued []int64
	if _, err := im.RequeueStranded(context.Background(), func(_ context.Context, id int64) { queued = append(queued, id) }); err != nil || len(queued) != 1 {
		t.Fatalf("queued %v %v", queued, err)
	}
}

// With the setting off, a second import of a download brings no side file of
// the first one back: what a person deleted stays deleted.
func TestLateSideFilesOnlyWithTheSetting(t *testing.T) {
	for _, on := range []string{"false", "true"} {
		w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
		ctx := context.Background()
		if _, err := SaveSideFiles(ctx, w.s, SideFiles{On: true, Types: []string{"srt"}}, domain.System); err != nil {
			t.Fatal(err)
		}
		im := &Importer{Store: w.s}
		earlyDownload(t, w, "downloading", map[int]float64{1: 1})
		if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(w.dl, packName, strings.TrimSuffix(ep(1), ".mkv")+".en.srt"), []byte("x"), 0o644)
		earlyDownload(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
		if err := w.s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE settings SET value = ? WHERE key = ?", on, SettingPackEpisodes)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
			t.Fatal(err)
		}
		if got := len(libSubs(t, w)); got != map[string]int{"false": 0, "true": 1}[on] {
			t.Errorf("setting %s: %d subtitles", on, got)
		}
	}
}

// With qBittorrent's ending on unfinished files the first episode is the only
// video on disk; the other episodes' subtitles are not its own.
func TestEarlyImportLeavesOtherEpisodesSubtitles(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	ctx := context.Background()
	if _, err := SaveSideFiles(ctx, w.s, SideFiles{On: true, Types: []string{"srt"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	dir, old := filepath.Join(w.dl, packName), time.Now().Add(-2*earlyQuiet)
	var seen []domain.SeenFile
	for n := 1; n <= 4; n++ {
		p := 0.0
		if n == 1 {
			p = 1
		}
		srt := strings.TrimSuffix(ep(n), ".mkv") + ".srt"
		seen = append(seen, domain.SeenFile{Name: packName + "/" + ep(n), Size: 2048, Progress: p, Priority: 1})
		if n == 1 {
			continue
		}
		seen = append(seen, domain.SeenFile{Name: packName + "/" + srt, Size: 5, Progress: 1, Priority: 1})
		_ = os.Rename(filepath.Join(dir, ep(n)), filepath.Join(dir, ep(n)+".!qB"))
		_ = os.WriteFile(filepath.Join(dir, srt), []byte(fmt.Sprintf("sub %d", n)), 0o644)
		_ = os.Chtimes(filepath.Join(dir, srt), old, old)
	}
	b, _ := json.Marshal(seen)
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET files_seen = ? WHERE id = ?", string(b), w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Importer{Store: w.s}).Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if !isPlaced(w.slot(t, 1)) {
		t.Fatalf("E01 is %s", w.slot(t, 1).State)
	}
	if got := libSubs(t, w); len(got) != 0 {
		t.Fatalf("E01 took the subtitles of other episodes: %q", got)
	}
}

// Anime numbered without seasons: the bigger file of an episode is waited for too.
func TestSameEpisodeByRunningNumber(t *testing.T) {
	if !sameEpisode("[GRP] Lab Show - 05 [720p].mkv", "[GRP] Lab Show - 05 [1080p].mkv") {
		t.Fatal("two files of episode 5 are not seen as one episode")
	}
	if sameEpisode("[GRP] Lab Show - 05 [720p].mkv", "[GRP] Lab Show - 06 [1080p].mkv") {
		t.Fatal("episodes 5 and 6 are seen as one")
	}
}

func earlyJob(w showWorld) *jobs.Run {
	return &jobs.Run{Job: jobs.Job{Attempt: 1, MaxAttempts: 5, Subject: &domain.Subject{Type: "download", ID: w.dlID}, Params: map[string]any{}}}
}

// The torrent ends while the job places its first episode: the same job takes the rest.
func TestEarlyImportJobTakesTheRestWhenTheTorrentEnds(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	ended := false
	im := &Importer{Store: w.s}
	im.OnImported = func(context.Context, int64) {
		if !ended {
			ended = true
			earlyDownload(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
		}
	}
	if err := im.HandleJob(context.Background(), earlyJob(w)); err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 4; n++ {
		if !isPlaced(w.slot(t, n)) {
			t.Fatalf("E%02d is %s (ended %v)", n, w.slot(t, n).State, ended)
		}
	}
}

// Paused after the import was asked for: the job waits, it did not fail.
func TestEarlyImportJobOfAPausedPackWaits(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "paused", map[int]float64{1: 1})
	if err := (&Importer{Store: w.s}).HandleJob(context.Background(), earlyJob(w)); err != nil {
		t.Fatalf("the job failed: %v", err)
	}
	if sl := w.slot(t, 1); sl.State != mediafiles.SlotDownloading {
		t.Fatalf("E01 is %s", sl.State)
	}
}

// Everything refused so far, with episodes still to import: the torrent is not a refused one.
func TestImportRefusedWaitsForTheOtherEpisodes(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	ctx := context.Background()
	earlyDownload(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
	exec := func(q string, a ...any) {
		if err := w.s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, a...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO imports (download_id, state, plan, from_path, kind, mode, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'rejected', '[]', '/data/x', 'episodes', 'auto', '2026-02-01T00:00:00Z', '{}', '2026-02-01T00:00:00Z', '{}')`, w.dlID)
	if ok, err := mediafiles.ImportRefused(ctx, w.s.Read(), w.dlID, []int64{w.slots[1], w.slots[2], w.slots[3], w.slots[4]}); err != nil || ok {
		t.Fatalf("refused with four episodes waiting: %v %v", ok, err)
	}
	for _, id := range w.slots {
		exec("UPDATE slots SET state = 'wanted', active_download_id = NULL WHERE id = ?", id)
	}
	if ok, err := mediafiles.ImportRefused(ctx, w.s.Read(), w.dlID, []int64{w.slots[1], w.slots[2], w.slots[3], w.slots[4]}); err != nil || !ok {
		t.Fatalf("not refused with nothing waiting: %v %v", ok, err)
	}
}

// The torrent ended before the job read it: one import took every episode,
// and the job says so.
func TestEarlyImportJobKeepsTheResultOfAFullImport(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	earlyDownload(t, w, "downloading", map[int]float64{1: 1})
	im := &Importer{Store: w.s}
	unlock := w.s.LockFiles() // another import is running
	done := make(chan error, 1)
	go func() { done <- im.HandleJob(context.Background(), earlyJob(w)) }()
	time.Sleep(300 * time.Millisecond)
	earlyDownload(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
	unlock()
	if err := <-done; err != nil {
		t.Fatalf("a full import is reported as failed: %v", err)
	}
	for n := 1; n <= 4; n++ {
		if !isPlaced(w.slot(t, n)) {
			t.Fatalf("E%02d is %s", n, w.slot(t, n).State)
		}
	}
}

// One episode refused early, the others placed: the end of the torrent brings
// the late subtitles and is no failure.
func TestEarlyImportEndsWellWithARefusedEpisode(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	ctx := context.Background()
	if _, err := SaveSideFiles(ctx, w.s, SideFiles{On: true, Types: []string{"srt"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, st := range []string{"needs_a_decision", "wanted"} {
		earlyDownload(t, w, "downloading", map[int]float64{2: 1, 3: 1, 4: 1})
		im, moved := &Importer{Store: w.s}, false
		if st == "needs_a_decision" {
			if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			_ = os.WriteFile(filepath.Join(w.dl, packName, strings.TrimSuffix(ep(2), ".mkv")+".en.srt"), []byte("late"), 0o644)
		}
		_ = w.s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE slots SET state = ?, file_id = NULL WHERE id = ?", st, w.slots[1])
			return err
		})
		earlyDownload(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
		im.OnImported = func(context.Context, int64) { moved = true }
		if err := im.HandleJob(ctx, earlyJob(w)); err != nil {
			t.Fatalf("%s: the job failed: %v", st, err)
		}
		if moved {
			t.Fatalf("%s: the after-import step ran with an episode unfilled", st)
		}
	}
	if got := libSubs(t, w); len(got) != 1 {
		t.Fatalf("late subtitles: %q", got)
	}
}

// refusedEarlyPack makes E01 a 480p file of a 1080p release, refused while the
// torrent is still coming; done names the episodes complete by then.
func refusedEarlyPack(t *testing.T, w showWorld, state string, done map[int]float64) {
	t.Helper()
	bad := strings.Replace(ep(1), "1080p", "480p", 1)
	_ = os.Rename(filepath.Join(w.dl, packName, ep(1)), filepath.Join(w.dl, packName, bad))
	earlyDownload(t, w, state, done)
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET files_seen = replace(files_seen, ?, ?) WHERE id = ?", ep(1), bad, w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * earlyQuiet)
	_ = os.Chtimes(filepath.Join(w.dl, packName, bad), old, old)
}

// An episode refused early counts at the end as it does in one whole import:
// no after-import step, and the torrent is not settled while it is wanted.
func TestEarlyRefusedEpisodeKeepsTheTorrent(t *testing.T) {
	for name, early := range map[string]map[int]float64{"the rest at the end": {1: 1}, "all before the end": {1: 1, 2: 1, 3: 1, 4: 1}} {
		t.Run(name, func(t *testing.T) {
			w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
			ctx, moved := context.Background(), 0
			im := &Importer{Store: w.s, OnImported: func(context.Context, int64) { moved++ }}
			refusedEarlyPack(t, w, "downloading", early)
			if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			if w.slot(t, 1).FileID != nil {
				t.Fatal("E01 was not refused")
			}
			moved = 0
			refusedEarlyPack(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1, 4: 1})
			if err := im.HandleJob(ctx, earlyJob(w)); err != nil {
				t.Fatal(err)
			}
			if !isPlaced(w.slot(t, 4)) || moved != 0 {
				t.Fatalf("E04 %s, after-import ran %d times", w.slot(t, 4).State, moved)
			}
			ids := []int64{w.slots[1], w.slots[2], w.slots[3], w.slots[4]}
			_ = w.s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE slots SET state = 'wanted' WHERE id = ?", w.slots[1])
				return err
			})
			if ok, err := mediafiles.ImportSettled(ctx, w.s.Read(), w.dlID, ids); err != nil || ok {
				t.Fatalf("settled with E01 wanted: %v %v", ok, err)
			}
		})
	}
}

// Every episode refused before the end: the finished torrent is told refused, once, and the job ends well.
func TestEarlyRefusedPackIsRefusedAtTheEnd(t *testing.T) {
	w := showSetup(t, []int{1, 2}, ep(1), ep(2))
	ctx, told := context.Background(), 0
	im := &Importer{Store: w.s}
	refusedEarlyPack(t, w, "downloading", map[int]float64{1: 1})
	if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	_ = w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'wanted', active_download_id = NULL")
		return err
	})
	refusedEarlyPack(t, w, "finished", map[int]float64{1: 1, 2: 1})
	im.OnDownloadRejected = func(context.Context, int64) { told++ }
	if err := im.HandleJob(ctx, earlyJob(w)); err != nil || told != 1 {
		t.Fatalf("job %v, told %d times", err, told)
	}
	if ok, err := mediafiles.ImportRefused(ctx, w.s.Read(), w.dlID, []int64{w.slots[1], w.slots[2]}); err != nil || !ok {
		t.Fatalf("not refused: %v %v", ok, err)
	}
}

// A replacement for the refused episode is on its way when the pack ends: the
// pack still ends well, as partly done.
func TestEarlyRefusedEpisodeWithAReplacementComing(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	ctx, moved := context.Background(), 0
	im := &Importer{Store: w.s}
	all := map[int]float64{1: 1, 2: 1, 3: 1, 4: 1}
	refusedEarlyPack(t, w, "downloading", all)
	if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		var d domain.Download
		if err := database.Get(ctx, tx, "downloads", w.dlID, &d); err != nil {
			return err
		}
		d.ID, d.ExternalID, d.SlotIDs, d.FinishedAt = 0, "other", []int64{w.slots[1]}, nil
		if _, err := database.Insert(tx, "downloads", &d, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET state = 'downloading', active_download_id = ? WHERE id = ?", d.ID, w.slots[1])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	refusedEarlyPack(t, w, "finished", all)
	im.OnImported = func(context.Context, int64) { moved++ }
	if err := im.HandleJob(ctx, earlyJob(w)); err != nil || moved != 0 {
		t.Fatalf("job %v, after-import ran %d times", err, moved)
	}
	var state string
	if err := w.s.Read().QueryRow("SELECT state FROM imports WHERE download_id = ? ORDER BY id DESC LIMIT 1", w.dlID).Scan(&state); err != nil || state != "partly_done" {
		t.Fatalf("newest import %q %v", state, err)
	}
}

// An import in the same millisecond as the finish is still told apart.
func TestImportsBeforeIsExact(t *testing.T) {
	w := showSetup(t, []int{1, 2}, ep(1), ep(2))
	at := time.Date(2026, 1, 2, 3, 4, 5, 600_000_500, time.UTC)
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		id, err := database.Insert(tx, "imports", &mediafiles.Import{DownloadID: &w.dlID, Kind: "episodes", Mode: "auto", State: "rejected"}, domain.System)
		if err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE imports SET created_at = ? WHERE id = ?", "2026-01-02T03:04:05.600000400Z", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		at   time.Time
		want bool
	}{{at, true}, {at.Add(-200), false}, {at.Add(time.Hour), true}} {
		if found, placed, err := mediafiles.ImportsBefore(context.Background(), w.s.Read(), w.dlID, c.at); err != nil || found != c.want || placed {
			t.Fatalf("%v: found %v placed %v %v", c.at, found, placed, err)
		}
	}
}
