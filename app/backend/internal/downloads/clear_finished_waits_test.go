package downloads

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// waitingPack is a Usenet season pack after its first import, run for real:
// E01 waits for a person because a file is in its way, E02 is in the Library,
// E03 waits because its file was still on its way.
func waitingPack(t *testing.T) (w *world, m *Manager, im *importer.Importer, spy *removeSpy, id int64, ids []int64, job string) {
	t.Helper()
	const pack = "Copper.Valley.S01.1080p.WEB.H264-HOLYARRS"
	ctx := context.Background()
	w, m, id, ids = packWorld(t)
	share, lib := t.TempDir(), t.TempDir()
	job = filepath.Join(share, "complete", pack)
	seen := ""
	for n, sid := range ids {
		file := fmt.Sprintf("Copper.Valley.S01E0%d.1080p.WEB.H264-HOLYARRS.mkv", n+1)
		seen += fmt.Sprintf(`,{"name":"%s/%s","size":2048,"progress":1,"priority":1}`, pack, file)
		w.exec(t, "UPDATE items SET kind = 'episode', numbers = ? WHERE id = (SELECT item_id FROM slots WHERE id = ?)", fmt.Sprintf(`{"season":1,"episode":%d}`, n+1), sid)
		if n < 2 {
			putFile(t, filepath.Join(job, file), 2048)
		}
	}
	w.exec(t, "UPDATE titles SET kind = 'show', name = 'Copper Valley', year = 2025")
	w.exec(t, "UPDATE library_folders SET kind = 'show', path = ?", lib)
	w.exec(t, "UPDATE releases SET name = ?", pack)
	w.exec(t, "UPDATE downloaders SET adapter = 'sabnzbd', protocol = 'usenet', writable = 1, clear_finished = 1, path_map = ?", `[{"theirs":"/downloads","ours":`+jsonStr(share)+`}]`)
	w.exec(t, "UPDATE downloads SET state = 'finished', progress = 1, save_path = '/downloads/complete', files_seen = ? WHERE id = ?", "["+seen[1:]+"]", id)
	w.exec(t, `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('what_to_pick', 'import_size_floors', 'false', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')
		ON CONFLICT (grp, key) DO UPDATE SET value = excluded.value`)
	spy = &removeSpy{content: "/downloads/complete/" + pack}
	m.Engine = func(domain.Downloader) (Engine, error) { return spy, nil }
	m.Forget(w.download(t, id).DownloaderID)
	im = &importer.Importer{Store: w.s, OnImported: m.ClearFinished, MayMove: func(domain.Downloader) bool { return true }}
	m.OnFinished = func(ctx context.Context, id int64) {
		if _, err := im.Import(ctx, id, false, domain.System); err != nil {
			t.Errorf("import: %v", err)
		}
	}
	plan, err := im.Import(ctx, id, true, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, plan.Plan[0].TargetPath, 5)
	m.OnFinished(ctx, id)
	if got := slotStates(t, w, ids); got[0] != "needs_a_decision" || got[1] != "in_library" || got[2] != "needs_a_decision" || len(spy.removed) != 0 {
		t.Fatalf("after the first import %v, removed %v", got, spy.removed)
	}
	return w, m, im, spy, id, ids, job
}

func putFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The last file of a pack arrives and the import tries it again by itself.
func lastEpisodeArrives(t *testing.T, w *world, m *Manager, id int64, ids []int64, job string) {
	t.Helper()
	putFile(t, filepath.Join(job, "Copper.Valley.S01E03.1080p.WEB.H264-HOLYARRS.mkv"), 2048)
	if err := m.importAgainWith(context.Background(), id, domain.System, importer.RetriesOnItsOwn); err != nil {
		t.Fatal(err)
	}
	if got := slotStates(t, w, ids); got[2] != "in_library" {
		t.Fatalf("after the next try %v", got)
	}
}

// Another try places everything it was woken for, so that import is done. The
// file of the episode on its card is still in the job folder only.
func TestAnotherTryKeepsAJobAnEpisodeWaitsIn(t *testing.T) {
	w, m, _, spy, id, ids, job := waitingPack(t)
	lastEpisodeArrives(t, w, m, id, ids, job)
	if _, err := os.Stat(filepath.Join(job, "Copper.Valley.S01E01.1080p.WEB.H264-HOLYARRS.mkv")); err != nil || len(spy.removed) != 0 {
		t.Fatalf("E01 waits for a person and its file is gone: %v, removed %v", err, spy.removed)
	}
}

// Replace it on one card keeps the job for the other one. Once that one is in
// the Library too, the job goes by itself.
func TestReplaceKeepsTheJobUntilTheLastEpisodeIsIn(t *testing.T) {
	w, m, im, spy, id, ids, job := waitingPack(t)
	if r, err := im.ReplaceTaken(context.Background(), ids[0], id, luis); err != nil || r.Outcome != "placed" {
		t.Fatalf("replace %+v %v", r, err)
	}
	if _, err := os.Stat(job); err != nil || len(spy.removed) != 0 {
		t.Fatalf("E03 still waits and its job is gone: %v, removed %v", err, spy.removed)
	}
	lastEpisodeArrives(t, w, m, id, ids, job)
	if _, err := os.Stat(job); err == nil || len(spy.removed) != 1 {
		t.Fatalf("everything is in and the job stayed: removed %v", spy.removed)
	}
}

// A job stays only while a Slot waits for this very download. One the person
// stopped looking for, or that another download fills, does not hold it.
func TestClearFinishedWaitsForItsOwnSlots(t *testing.T) {
	for _, c := range []struct {
		state   string
		other   bool // another download fills it now
		cleared bool
	}{
		{state: "needs_a_decision"}, {state: "importing"}, {state: "downloading"},
		{state: "searching"}, // from its card, which it may come back to
		{state: "wanted", cleared: true}, {state: "better_wanted", cleared: true}, {state: "in_library", cleared: true}, {state: "removed", cleared: true},
		{state: "needs_a_decision", other: true, cleared: true}, {state: "downloading", other: true, cleared: true},
	} {
		t.Run(fmt.Sprintf("%s, other %v", c.state, c.other), func(t *testing.T) {
			w, m, id, spy := usenetDownload(t)
			active := id
			if c.other {
				if err := w.s.Read().QueryRow("SELECT max(id) + 1 FROM downloads").Scan(&active); err != nil {
					t.Fatal(err)
				}
				w.exec(t, `INSERT INTO downloads (id, created_at, created_by, updated_at, updated_by, downloader_id, slot_ids, external_id, state, started_by)
					SELECT ?, created_at, created_by, updated_at, updated_by, downloader_id, slot_ids, 'other', 'downloading', started_by FROM downloads WHERE id = ?`, active, id)
			}
			w.exec(t, "UPDATE slots SET state = ?, active_download_id = ? WHERE id = ?", c.state, active, w.slotID)
			m.ClearFinished(context.Background(), id)
			if got := len(spy.removed) == 1; got != c.cleared {
				t.Fatalf("cleared %v, want %v", got, c.cleared)
			}
		})
	}
}

// Search again on a card may find nothing, and then the card is back with the
// file it had. No clean-up takes the download while the search runs.
func TestSearchAgainKeepsItsDownload(t *testing.T) {
	for name, c := range map[string]struct{ protocol, imported string }{
		"refused Usenet job": {"usenet", "rejected"}, "refused torrent": {"torrent", "rejected"}, "seeded torrent": {"torrent", "done"},
	} {
		t.Run(name, func(t *testing.T) {
			w, m, id, eng := refusedSeeding(t, Job{Detail: "uploading", Ratio: 2})
			w.exec(t, "UPDATE downloaders SET protocol = ?", c.protocol)
			w.exec(t, "UPDATE imports SET state = ?", c.imported)
			clean := func() {
				if err := m.Discard(context.Background(), id); err != nil {
					t.Fatal(err)
				}
				m.cleanSeeded(context.Background())
			}
			w.exec(t, "UPDATE slots SET state = 'searching', active_download_id = ?", id)
			if clean(); len(eng.removed) != 0 {
				t.Fatalf("removed %v while its episode is searched again", eng.removed)
			}
			w.exec(t, "UPDATE slots SET active_download_id = NULL") // another download has it now
			if clean(); len(eng.removed) != 1 {
				t.Fatalf("removed %v with nothing waiting", eng.removed)
			}
		})
	}
}

// The card of an episode keeps its choice when a later import placed another
// episode or stopped for it. Taking the last choice clears the job.
func TestReplaceAfterALaterImportClearsTheJob(t *testing.T) {
	for name, both := range map[string]bool{"the other one went in by itself": false, "a file in the way of both": true} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			w, m, im, spy, id, ids, job := waitingPack(t)
			cards := ids[:1]
			if both {
				e03 := filepath.Join(job, "Copper.Valley.S01E03.1080p.WEB.H264-HOLYARRS.mkv")
				putFile(t, e03, 2048)
				plan, err := im.Import(ctx, id, true, domain.System)
				if err != nil {
					t.Fatal(err)
				}
				for _, st := range plan.Plan {
					if st.SourceFile == e03 {
						putFile(t, st.TargetPath, 7)
					}
				}
				if err := m.importAgainWith(ctx, id, domain.System, importer.RetriesOnItsOwn); err != nil {
					t.Fatal(err)
				}
				cards = []int64{ids[2], ids[0]}
			} else {
				lastEpisodeArrives(t, w, m, id, ids, job)
			}
			for _, slot := range cards {
				if r, err := im.ReplaceTaken(ctx, slot, id, luis); err != nil || r.Outcome != "placed" {
					t.Fatalf("replace %+v %v", r, err)
				}
			}
			if _, err := os.Stat(job); err == nil || len(spy.removed) != 1 {
				t.Fatalf("everything is in and the job stayed: removed %v", spy.removed)
			}
		})
	}
}

// A plugin hands back only the episodes it was asked for. The job still holds
// the only copy of a video no episode fits, until a person places it.
func TestAPluginsPackKeepsTheJobOfAnExtraVideo(t *testing.T) {
	ctx := context.Background()
	w, m, im, spy, id, ids, job := waitingPack(t)
	if r, err := im.ReplaceTaken(ctx, ids[0], id, luis); err != nil || r.Outcome != "placed" {
		t.Fatalf("replace %+v %v", r, err)
	}
	extra := filepath.Join(job, "Copper.Valley.S01E09.1080p.WEB.H264-HOLYARRS.mkv")
	putFile(t, extra, 2048)
	w.exec(t, "UPDATE downloads SET files_seen = json_insert(files_seen, '$[#]', json_object('name', ?, 'size', 2048, 'progress', 1, 'priority', 1)) WHERE id = ?",
		filepath.Base(job)+"/"+filepath.Base(extra), id)
	out, asked := t.TempDir(), 0
	im.Check = func(_ context.Context, ask importer.CheckAsk) importer.CheckAnswer {
		asked++
		for _, f := range ask.Import {
			putFile(t, filepath.Join(out, filepath.Base(f)), 512)
		}
		return importer.CheckAnswer{Answer: importer.CheckReplace, Dir: out}
	}
	lastEpisodeArrives(t, w, m, id, ids, job)
	if _, err := os.Stat(extra); err != nil || asked == 0 || len(spy.removed) != 0 {
		t.Fatalf("asked %d times, the only copy of the extra video: %v, removed %v", asked, err, spy.removed)
	}
	if rs, err := im.ImportByHand(ctx, []importer.ByHandItem{{Path: extra, SlotID: ids[1], Replace: true}}, luis); err != nil || rs[0].Outcome != "placed" {
		t.Fatalf("by hand %+v %v", rs, err)
	}
	if len(spy.removed) != 1 {
		t.Fatalf("everything is placed and the job stayed: removed %v", spy.removed)
	}
}
