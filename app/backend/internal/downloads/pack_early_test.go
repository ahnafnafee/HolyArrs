package downloads

import (
	"context"
	"fmt"
	"path"
	"slices"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// earlyWorld is the lab pack as a plain torrent of four episodes that
// qBittorrent runs by itself: every Slot waits for it, no files are chosen.
func earlyWorld(t *testing.T) (*world, *Manager, int64, *[]int64) {
	t.Helper()
	w, m, slots := packWindowWorld(t, true)
	ctx := context.Background()
	id, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	w.exec(t, "UPDATE downloads SET state = 'downloading', pack_files = NULL, slot_ids = ?, files_seen = '[{\"name\":\"x\",\"size\":1}]' WHERE id = ?", jsonIDs(slots), id)
	for _, s := range slots {
		w.exec(t, "UPDATE slots SET state = 'downloading', active_download_id = ? WHERE id = ?", id, s)
	}
	w.fake.set(hash, map[string]any{"name": "Lab.Show.S01.1080p", "category": "holyarrs", "state": "downloading", "progress": 0.3, "save_path": "/data/downloads/complete", "size": 4000})
	w.exec(t, "INSERT OR REPLACE INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('links', ?, 'true', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')", SettingEarlyEpisodes)
	w.fake.steps = nil
	var queued []int64
	m.QueueImport = func(_ context.Context, id int64) error { queued = append(queued, id); return nil }
	return w, m, id, &queued
}

// look runs one pass over the download as the poll does, a minute on.
func look(t *testing.T, w *world, m *Manager, id int64) {
	t.Helper()
	ctx := context.Background()
	w.mu.Lock()
	w.clock = w.clock.Add(time.Minute)
	w.mu.Unlock()
	d := w.download(t, id)
	dr := w.downloader(t, d.DownloaderID)
	e, err := m.engine(ctx, dr)
	if err != nil {
		t.Fatal(err)
	}
	m.packEarly(ctx, dr, &d, e, m.settings(ctx))
}

func setFile(w *world, i int, progress float64, priority int) {
	w.fake.files[hash][i]["progress"] = progress
	w.fake.files[hash][i]["priority"] = priority
}

func TestPackEarlyFetchesTheNextEpisodesFirstAndAsksForEachFinishedOne(t *testing.T) {
	w, m, id, queued := earlyWorld(t)
	setFile(w, 0, 1, 1)
	setFile(w, 1, 0.2, 1)
	look(t, w, m, id)
	if want := []string{"prio 1=7", "prio 2=6"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
	if !slices.Equal(*queued, []int64{id}) {
		t.Fatalf("import asked for %v", *queued)
	}
	d := w.download(t, id)
	if len(d.FilesSeen) != 5 || d.FilesSeen[0].Progress != 1 || d.FilesSeen[1].Progress != 0.2 {
		t.Fatalf("files seen %+v", d.FilesSeen)
	}
	// A pass inside the quiet time does nothing.
	w.fake.steps = nil
	d = w.download(t, id)
	dr := w.downloader(t, d.DownloaderID)
	e, _ := m.engine(context.Background(), dr)
	m.packEarly(context.Background(), dr, &d, e, m.settings(context.Background()))
	if len(w.fake.steps) != 0 || len(*queued) != 1 {
		t.Fatalf("steps %v, asked %v", w.fake.steps, *queued)
	}
	// E02 finishes, qBittorrent kept the two priorities: E03 is next, E04 follows it and E02, finished, drops out.
	setFile(w, 1, 1, 7)
	setFile(w, 2, 0.1, 6)
	look(t, w, m, id)
	if want := []string{"prio 2=7", "prio 3=6"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
	if len(*queued) != 2 {
		t.Fatalf("import asked for %v", *queued)
	}
	// Nothing new: one more ask once the file is quiet, then none.
	look(t, w, m, id)
	if len(*queued) != 2 {
		t.Fatalf("asked too soon: %v", *queued)
	}
	look(t, w, m, id)
	if len(*queued) != 3 {
		t.Fatalf("settle ask: %v", *queued)
	}
	look(t, w, m, id)
	if len(*queued) != 3 {
		t.Fatalf("asked again with nothing new: %v", *queued)
	}
}

func TestPackEarlyDropsThePriorityOfAnEpisodeNoLongerNext(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	setFile(w, 0, 0, 0) // E01 is skipped at first
	look(t, w, m, id)   // so E02 and E03 come first
	setFile(w, 0, 0, 1) // now it is wanted again
	setFile(w, 1, 0.1, 7)
	setFile(w, 2, 0.1, 6)
	w.fake.steps = nil
	look(t, w, m, id)
	if want := []string{"prio 0=7", "prio 1=6", "prio 2=1"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
}

func TestPackEarlySkipsFilesTheClientSkips(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	setFile(w, 0, 0, 0) // unticked in the client
	look(t, w, m, id)
	if want := []string{"prio 1=7", "prio 2=6"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
}

func TestPackEarlyLeavesOtherDownloadsAlone(t *testing.T) {
	cases := map[string]func(t *testing.T, w *world, m *Manager, id int64){
		"one episode": func(t *testing.T, w *world, _ *Manager, id int64) {
			w.exec(t, "UPDATE downloads SET slot_ids = json_array(slot_ids ->> 0) WHERE id = ?", id)
		},
		"season pack by window": func(t *testing.T, w *world, _ *Manager, id int64) {
			w.exec(t, "UPDATE downloads SET pack_files = '[]' WHERE id = ?", id)
		},
		"another client": func(t *testing.T, w *world, _ *Manager, id int64) {
			w.exec(t, "UPDATE downloaders SET adapter = 'deluge'")
		},
		"setting off": func(t *testing.T, w *world, _ *Manager, id int64) {
			w.exec(t, "INSERT OR REPLACE INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('links', ?, 'false', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')", SettingEarlyEpisodes)
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			w, m, id, queued := earlyWorld(t)
			setFile(w, 0, 1, 1)
			change(t, w, m, id)
			look(t, w, m, id)
			if len(w.fake.steps) != 0 || len(*queued) != 0 {
				t.Fatalf("steps %v, asked %v", w.fake.steps, *queued)
			}
			var n int
			_ = w.s.Read().QueryRow("SELECT COUNT(*) FROM downloads WHERE id = ? AND files_seen LIKE '%progress%'", id).Scan(&n)
			if n != 0 {
				t.Fatal("recorded file progress")
			}
		})
	}
}

// qBittorrent keeps the torrent in its folder for incomplete torrents: the
// episodes are still fetched in order, but nothing is imported before the
// files move to the save folder at the end.
func TestPackEarlyImportsNothingFromTheTempFolder(t *testing.T) {
	w, m, id, queued := earlyWorld(t)
	w.fake.set(hash, map[string]any{"content_path": "/data/downloads/incomplete/Lab.Show.S01.1080p"})
	setFile(w, 0, 1, 1)
	look(t, w, m, id)
	if want := []string{"prio 1=7", "prio 2=6"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
	if len(*queued) != 0 {
		t.Fatalf("import asked for %v", *queued)
	}
	// In the save folder, the same pack is imported early.
	setFile(w, 2, 0.1, 6)
	w.fake.set(hash, map[string]any{"content_path": "/data/downloads/complete/Lab.Show.S01.1080p"})
	setFile(w, 1, 1, 7)
	look(t, w, m, id)
	if len(*queued) != 1 {
		t.Fatalf("import asked for %v", *queued)
	}
}

func TestInTempFolder(t *testing.T) {
	for _, c := range []struct {
		save, content string
		want          bool
	}{
		{"/dl", "/dl/Pack", false},
		{"/dl/", "/dl", false},
		{"", "/tmp/Pack", false},
		{"/dl", "", false},
		{"/dl", "/incomplete/Pack", true},
		{"/dl", "/dl/incomplete/Pack", true},
		{`D:\dl`, `D:\temp\Pack`, true},
	} {
		if got := inTempFolder(Job{SavePath: c.save, ContentPath: c.content}); got != c.want {
			t.Errorf("save %q content %q: %v", c.save, c.content, got)
		}
	}
}

// Finished, seeding already over, one episode imported early and the last
// import not run yet: the torrent and its files must stay.
func TestPackEarlySeedCleanupWaitsForTheLastEpisodes(t *testing.T) {
	w, m, id, eng := seededDownload(t, "qbittorrent", `{"delete_files":true}`, Job{Detail: "stoppedUP", Ratio: 1})
	d := w.download(t, id)
	for _, q := range []string{
		fmt.Sprintf("UPDATE slots SET state = 'downloading', active_download_id = %d, file_id = NULL WHERE id = %d", id, d.SlotIDs[0]),
		fmt.Sprintf("UPDATE downloads SET slot_ids = '[%d,999]' WHERE id = %d", d.SlotIDs[0], id), // the other one is placed
	} {
		if err := execSQL(w, q); err != nil {
			t.Fatal(err)
		}
	}
	m.cleanSeeded(context.Background())
	if len(eng.removed) != 0 {
		t.Fatalf("removed %v while a Slot still waits for this download", eng.removed)
	}
}

// A person's own file priority stays.
func TestPackEarlyKeepsAPriorityAPersonSet(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	setFile(w, 0, 0.1, 7)
	setFile(w, 1, 0.1, 7)
	setFile(w, 3, 0, 7) // the person wants E04 first too
	look(t, w, m, id)
	if len(w.fake.steps) != 0 {
		t.Fatalf("changed the person's choice: %v", w.fake.steps)
	}
}

// Marked failed halfway: the episodes already imported stay, only the rest
// is searched again.
func TestPackEarlyMarkFailedKeepsTheImportedEpisodes(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	d := w.download(t, id)
	w.exec(t, "UPDATE slots SET state = 'in_library', active_download_id = NULL WHERE id = ?", d.SlotIDs[0])
	var again []int64
	m.OnFailed = func(_ context.Context, s int64) { again = append(again, s) }
	if err := m.MarkFailed(context.Background(), id, domain.System, ""); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(again, d.SlotIDs[1:]) {
		t.Fatalf("searched again %v, want %v", again, d.SlotIDs[1:])
	}
	var st string
	_ = w.s.Read().QueryRow("SELECT state FROM slots WHERE id = ?", d.SlotIDs[0]).Scan(&st)
	if st != "in_library" {
		t.Fatalf("the imported episode is %s", st)
	}
}

// After a restart the order goes on and a finished episode is asked for again.
func TestPackEarlyGoesOnAfterARestart(t *testing.T) {
	w, m, id, queued := earlyWorld(t)
	look(t, w, m, id)
	setFile(w, 0, 1, 7)
	setFile(w, 1, 1, 7)
	m.early = nil
	w.fake.steps = nil
	look(t, w, m, id)
	if want := []string{"prio 2=7", "prio 3=6"}; !slices.Equal(w.fake.steps, want) || len(*queued) != 1 {
		t.Fatalf("steps %v, asked %v", w.fake.steps, *queued)
	}
}

// Anime numbered without seasons is fetched in order too.
func TestPackEarlyOrdersByRunningNumber(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	for i, n := range []int{3, 1, 4, 2} {
		w.fake.files[hash][i]["name"] = fmt.Sprintf("Lab Show/[GRP] Lab Show - %02d [1080p].mkv", n)
		setFile(w, i, 0, 1)
	}
	look(t, w, m, id)
	if want := []string{"prio 1=7", "prio 3=6"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
}

// Openings, endings and bonus clips carry numbers of their own; they are not
// episodes 1 and 2.
func TestPackEarlyLeavesExtrasAlone(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	for i, n := range []string{"Extras/[GRP] Lab Show - NCOP 01.mkv", "[GRP] Lab Show - NCED 02b.mkv", "[GRP] Lab Show - 01 [1080p].mkv", "[GRP] Lab Show - 02 [1080p].mkv"} {
		w.fake.files[hash][i]["name"] = "Lab Show/" + n
		setFile(w, i, 0, 1)
	}
	look(t, w, m, id)
	if want := []string{"prio 2=7", "prio 3=6"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
}

func TestPackExtra(t *testing.T) {
	for name, want := range map[string]bool{
		"Lab Show/Extras/Interview 01.mkv":                true,
		`Lab Show\Bonus\Clip 1.mkv`:                       true,
		"Lab Show/SPs/Lab Show - SP 01.mkv":               true,
		"Lab Show/Specials/Lab Show - 01.mkv":             true,
		"Lab Show/NC/Lab Show - 01.mkv":                   true,
		"Lab Show/Menus/Menu 01.mkv":                      true,
		"Lab Show/Lab Show - NCOP1.mkv":                   true,
		"Lab Show/Lab Show - NCED 02b.mkv":                true,
		"Lab Show/[GRP] Lab Show - OP 01.mkv":             true,
		"Lab Show/[GRP] Lab Show - ED2.mkv":               true,
		"Lab Show/[GRP] Lab Show - PV 01.mkv":             true,
		"Lab Show/[GRP] Lab Show - CM 03.mkv":             true,
		"Lab Show/[GRP] Lab Show - Menu 01.mkv":           true,
		"Lab Show/[GRP] Lab Show - Preview 05.mkv":        true,
		"Lab Show/Lab Show - Creditless Opening 01.mkv":   true,
		"Extras/Extras S01E01.mkv":                        false,
		"Extras.S01.1080p/Extras.S01E02.mkv":              false,
		"Lab Show/Season 1/Lab Show S01E01.mkv":           false,
		"Lab Show/Lab Show - 01 [NCOPIES].mkv":            false,
		"Lab Show/Lab Show - 05 [NCOP].mkv":               false,
		"Lab Show/Lab.Show.S01E03.The.Menu.2.mkv":         false,
		"Lab Show/Lab Show - S01E07 - Trailer 2.mkv":      false,
		"Lab Show/Lab Show - 01 (BD 1080p) [ED2K].mkv":    false,
		"Lab Show/Lab.Show.S01E01.720p.HDTV.x264-cm8.mkv": false,
		"Lab Show/Lab Show - 01 [1080p x264-cm8].mkv":     false,
		"Lab Show/OVA/Lab Show - 01.mkv":                  true,
		"Lab Show/[GRP] Ed 01 [1080p].mkv":                false,
		"Lab Show/Lab Show - Opening Night 01.mkv":        false,
	} {
		if got := packExtra(name, true, showOf(name)); got != want {
			t.Errorf("%s: extra %v, want %v", name, got, want)
		}
	}
	// A pack with no folder of its own: a bonus folder can be the outermost one.
	if !packExtra("Extras/Interview 01.mkv", false, nil) || packExtra("Lab Show S01E01.mkv", false, showOf("Lab Show S01E01.mkv")) {
		t.Error("a bonus folder at the top of a pack without a folder of its own")
	}
}

func showOf(name string) *releasename.ShowNumbers {
	return releasename.Parse(path.Base(name), releasename.Hints{Show: true}).Show
}

// A special loose at the top of a batch is not the next episode.
func TestPackEarlySkipsSpecials(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	for i, n := range []string{"[GRP] Lab Show - SP 01 [1080p].mkv", "Lab.Show.S00E01.Pilot.mkv", "[GRP] Lab Show - 01 [1080p].mkv", "[GRP] Lab Show - 02 [1080p].mkv"} {
		w.fake.files[hash][i]["name"] = "Lab Show/" + n
		setFile(w, i, 0, 1)
	}
	look(t, w, m, id)
	if want := []string{"prio 2=7", "prio 3=6"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
}

func TestRootFolder(t *testing.T) {
	for _, c := range []struct {
		names []string
		want  bool
	}{
		{[]string{"Lab Show/E01.mkv", "Lab Show/Extras/Clip.mkv"}, true},
		{[]string{`Lab Show\E01.mkv`, "Lab Show/E02.mkv"}, true},
		{[]string{"Lab Show S01E01.mkv", "Extras/Clip.mkv"}, false},
		{[]string{"A/E01.mkv", "B/E02.mkv"}, false},
		{nil, false},
	} {
		var files []File
		for _, n := range c.names {
			files = append(files, File{Name: n})
		}
		if got := rootFolder(files); got != c.want {
			t.Errorf("%v: rooted %v, want %v", c.names, got, c.want)
		}
	}
}

// A pack with no folder of its own can still hold a bonus folder at the top.
func TestPackEarlySkipsABonusFolderAtTheTop(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	for i, n := range []string{"Extras/Lab Show S01E01 Interview.mkv", "Lab Show S01E01.mkv", "Lab Show S01E02.mkv", "Lab Show S01E03.mkv"} {
		w.fake.files[hash][i]["name"] = n
		setFile(w, i, 0, 1)
	}
	look(t, w, m, id)
	if want := []string{"prio 1=7", "prio 2=6"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
}

// A person who raises the second episode to the top is not overruled.
func TestPackEarlyKeepsAPriorityAPersonRaised(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	look(t, w, m, id)
	setFile(w, 0, 0.1, 7)
	setFile(w, 1, 0.1, 7) // the pass set 6; the person wants it as fast
	w.fake.steps = nil
	look(t, w, m, id)
	if len(w.fake.steps) != 0 {
		t.Fatalf("changed the person's choice: %v", w.fake.steps)
	}
}

// When the second call to the Downloader fails, the first one's change is
// still the pass's own and is not taken for a person's.
func TestPackEarlyHalfDoneChangeIsStillItsOwn(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	calls := 0
	w.fake.prioWait = func() {
		w.fake.mu.Lock()
		calls++
		w.fake.prioFails = calls == 2
		w.fake.mu.Unlock()
	}
	look(t, w, m, id)
	if want := []string{"prio 0=7"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
	setFile(w, 0, 0.1, 7)
	w.fake.steps = nil
	look(t, w, m, id)
	if want := []string{"prio 1=6"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("after the failed call: steps %v, want %v", w.fake.steps, want)
	}
}

// An episode another download fills now keeps its state when the pack stalls.
func TestStalledPackLeavesAnotherDownloadsEpisode(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	d := w.download(t, id)
	w.exec(t, "CREATE TEMP TABLE d2 AS SELECT * FROM downloads WHERE id = ?", id)
	w.exec(t, "UPDATE d2 SET id = 9999, external_id = 'other'")
	w.exec(t, "INSERT INTO downloads SELECT * FROM d2")
	w.exec(t, "UPDATE slots SET active_download_id = 9999 WHERE id = ?", d.SlotIDs[0])
	d.State = "stalled"
	m.stateMoved(context.Background(), &d)
	state := func(id int64) (s string) {
		_ = w.s.Read().QueryRow("SELECT state FROM slots WHERE id = ?", id).Scan(&s)
		return s
	}
	if got := state(d.SlotIDs[0]); got != "downloading" {
		t.Fatalf("the other download's episode is %s", got)
	}
	if got := state(d.SlotIDs[1]); got != "stalled" {
		t.Fatalf("the pack's own episode is %s", got)
	}
}

// A sample of the first episode is not the first episode.
func TestPackEarlySkipsSamples(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	for i, n := range []string{"Sample/Lab.Show.S01E01.mkv", "Lab.Show.S01E01.sample.mkv", "Lab.Show.S01E01.mkv", "Lab.Show.S01E02.mkv"} {
		w.fake.files[hash][i]["name"] = "Lab.Show.S01/" + n
		setFile(w, i, 0, 1)
	}
	look(t, w, m, id)
	if want := []string{"prio 2=7", "prio 3=6"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
}

// After a restart mid-download, or an update from a build that set two files
// to 7, the order goes on instead of being taken for a person's choice.
func TestPackEarlyGoesOnMidDownloadAfterARestart(t *testing.T) {
	for _, prios := range [][2]int{{7, 6}, {7, 7}} {
		w, m, id, _ := earlyWorld(t)
		setFile(w, 0, 1, 1)
		setFile(w, 1, 0.5, prios[0])
		setFile(w, 2, 0.1, prios[1])
		look(t, w, m, id) // the first pass since the start
		setFile(w, 1, 1, 7)
		setFile(w, 2, 0.1, 6)
		w.fake.steps = nil
		look(t, w, m, id)
		if want := []string{"prio 2=7", "prio 3=6"}; !slices.Equal(w.fake.steps, want) {
			t.Fatalf("%v: steps %v, want %v", prios, w.fake.steps, want)
		}
	}
}

// A person's own priorities found after a restart are still left alone.
func TestPackEarlyKeepsAPersonsPriorityAfterARestart(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	setFile(w, 2, 0.1, 2)
	look(t, w, m, id)
	if len(w.fake.steps) != 0 {
		t.Fatalf("changed the person's choice: %v", w.fake.steps)
	}
}
