package downloads

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// extraVideoPack is waitingPack with two videos no episode fits, after the
// import that found them. E01 is still on its card, unless e01 places it.
func extraVideoPack(t *testing.T, e01 bool) (w *world, im *importer.Importer, spy *removeSpy, ids []int64, job string, extras []string) {
	t.Helper()
	w, m, im, spy, id, ids, job := waitingPack(t)
	if e01 {
		if r, err := im.ReplaceTaken(context.Background(), ids[0], id, luis); err != nil || r.Outcome != "placed" {
			t.Fatalf("replace %+v %v", r, err)
		}
	}
	for _, name := range []string{"Copper.Valley.S01E08.1080p.WEB.H264-HOLYARRS.mkv", "Copper.Valley.S01E09.1080p.WEB.H264-HOLYARRS.mkv"} {
		extra := filepath.Join(job, name)
		putFile(t, extra, 2048)
		w.exec(t, "UPDATE downloads SET files_seen = json_insert(files_seen, '$[#]', json_object('name', ?, 'size', 2048, 'progress', 1, 'priority', 1)) WHERE id = ?",
			filepath.Base(job)+"/"+name, id)
		extras = append(extras, extra)
	}
	lastEpisodeArrives(t, w, m, id, ids, job)
	jobStays(t, spy, job, "two extra videos wait")
	return w, im, spy, ids, job, extras
}

func byHand(t *testing.T, im *importer.Importer, items ...importer.ByHandItem) {
	t.Helper()
	rs, err := im.ImportByHand(context.Background(), items, luis)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rs {
		if r.Outcome != "placed" {
			t.Fatalf("by hand %+v", r)
		}
	}
}

func jobStays(t *testing.T, spy *removeSpy, job, why string) {
	t.Helper()
	if _, err := os.Stat(job); err != nil || len(spy.removed) != 0 {
		t.Fatalf("%s and the job is gone: %v, removed %v", why, err, spy.removed)
	}
}

func jobGone(t *testing.T, spy *removeSpy, job string) {
	t.Helper()
	if _, err := os.Stat(job); err == nil || len(spy.removed) != 1 {
		t.Fatalf("nothing waits any more and the job stayed: removed %v", spy.removed)
	}
}

// The last extra video of a pack placed by hand clears the job, never an earlier one.
func TestImportByHandClearsTheJobAfterTheLastExtraVideo(t *testing.T) {
	_, im, spy, ids, job, extras := extraVideoPack(t, true)
	byHand(t, im, importer.ByHandItem{Path: extras[0], SlotID: ids[1], Replace: true})
	jobStays(t, spy, job, "the other extra video waits")
	byHand(t, im, importer.ByHandItem{Path: extras[1], SlotID: ids[2], Replace: true})
	jobGone(t, spy, job)
}

// Both picked in one go: the job goes once, after the last file is placed.
func TestImportByHandOfAllExtraVideosClearsTheJobOnce(t *testing.T) {
	_, im, spy, ids, job, extras := extraVideoPack(t, true)
	byHand(t, im, importer.ByHandItem{Path: extras[0], SlotID: ids[1], Replace: true}, importer.ByHandItem{Path: extras[1], SlotID: ids[2], Replace: true, Mode: "move"})
	jobGone(t, spy, job)
}

// An episode on its card holds the job after every extra video is placed.
// Placing that one by hand too clears it.
func TestImportByHandKeepsTheJobAnEpisodeWaitsIn(t *testing.T) {
	w, im, spy, ids, job, extras := extraVideoPack(t, false)
	byHand(t, im, importer.ByHandItem{Path: extras[0], SlotID: ids[1], Replace: true}, importer.ByHandItem{Path: extras[1], SlotID: ids[2], Replace: true})
	jobStays(t, spy, job, "E01 waits for a person")
	var lib string
	if err := w.s.Read().QueryRow("SELECT path FROM library_folders WHERE kind = 'show'").Scan(&lib); err != nil {
		t.Fatal(err)
	}
	blocking, _ := filepath.Glob(filepath.Join(lib, "*", "*", "*E01*"))
	if len(blocking) != 1 {
		t.Fatalf("the file in the way of E01: %v", blocking)
	}
	if err := os.Remove(blocking[0]); err != nil {
		t.Fatal(err)
	}
	byHand(t, im, importer.ByHandItem{Path: filepath.Join(job, "Copper.Valley.S01E01.1080p.WEB.H264-HOLYARRS.mkv"), SlotID: ids[0]})
	jobGone(t, spy, job)
}

// An episode the import refused is wanted again and on no card. Its file is
// still in the job only, so the job stays, also when a card taken since made
// the newest import a done one, and when the episode is not kept up to date.
func TestImportByHandKeepsTheJobOfARefusedEpisode(t *testing.T) {
	for name, c := range map[string]struct {
		keep     int
		lastCard bool
	}{"kept up to date": {1, false}, "not kept up to date": {0, false}, "a card taken last": {1, true}} {
		t.Run(name, func(t *testing.T) {
			w, im, spy, ids, job, extras := extraVideoPack(t, !c.lastCard)
			w.exec(t, "UPDATE items SET keep_up_to_date = ?", c.keep)
			w.exec(t, "UPDATE slots SET state = 'wanted', file_id = NULL, active_download_id = NULL WHERE id = ?", ids[1])
			if c.lastCard {
				var id int64
				if err := w.s.Read().QueryRow("SELECT active_download_id FROM slots WHERE id = ?", ids[0]).Scan(&id); err != nil {
					t.Fatal(err)
				}
				if r, err := im.ReplaceTaken(context.Background(), ids[0], id, luis); err != nil || r.Outcome != "placed" {
					t.Fatalf("replace %+v %v", r, err)
				}
			}
			byHand(t, im, importer.ByHandItem{Path: extras[0], SlotID: ids[0], Replace: true}, importer.ByHandItem{Path: extras[1], SlotID: ids[2], Replace: true})
			jobStays(t, spy, job, "E02 has no file yet")
		})
	}
}

// A file from elsewhere says nothing about the job, and neither does a refused one.
func TestImportByHandOfAnotherFileLeavesTheJob(t *testing.T) {
	w, im, spy, ids, job, extras := extraVideoPack(t, true)
	elsewhere := t.TempDir()
	if _, err := importer.SaveImportFolders(context.Background(), w.s, []string{elsewhere}, luis); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(elsewhere, "Copper.Valley.S01E02.1080p.WEB.H264-HOLYARRS.mkv")
	putFile(t, other, 2048)
	calls := 0
	im.OnImported = func(context.Context, int64) { calls++ }
	byHand(t, im, importer.ByHandItem{Path: other, SlotID: ids[1], Replace: true})
	rs, err := im.ImportByHand(context.Background(), []importer.ByHandItem{{Path: extras[0], SlotID: ids[1]}}, domain.System)
	if err != nil || rs[0].Outcome != "refused" || calls != 0 {
		t.Fatalf("%+v %v, asked for the clear %d times", rs, err, calls)
	}
	jobStays(t, spy, job, "two extra videos wait")
}
