package downloads

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// ownTypeSpy is a plugin's download client that holds jobs and records what
// it was asked to remove.
type ownTypeSpy struct {
	removeSpy
	jobs    []Job
	listErr error
}

func (s *ownTypeSpy) List(context.Context, string) ([]Job, error) { return s.jobs, s.listErr }

// ownTypeDownload is an imported download of a plugin's own type, saved in a
// folder named after its id, as slskd does.
func ownTypeDownload(t *testing.T) (*world, *Manager, int64, *ownTypeSpy) {
	t.Helper()
	w, m := setup(t)
	id := grabbed(t, w, m)
	if err := execSQL(w, `UPDATE downloaders SET adapter = 'plugin', protocol = 'soulseek', url = 'plugin://slskd', writable = 1, clear_finished = 1`); err != nil {
		t.Fatal(err)
	}
	if err := execSQL(w, `UPDATE downloads SET external_id = 'slsk-1', state = 'finished'`); err != nil {
		t.Fatal(err)
	}
	// The import placed the file, so its Slot no longer waits for the download.
	if err := execSQL(w, `UPDATE slots SET state = 'in_library', active_download_id = NULL`); err != nil {
		t.Fatal(err)
	}
	spy := &ownTypeSpy{jobs: []Job{{ID: "slsk-1", Name: "Album", State: StateFinished, ContentPath: "/data/downloads/holyarrs/slsk-1"}}}
	m.Engine = func(domain.Downloader) (Engine, error) { return spy, nil }
	m.Forget(w.download(t, id).DownloaderID)
	return w, m, id, spy
}

func clearSummary(t *testing.T, w *world, kind string, id int64) string {
	t.Helper()
	var said string
	if err := w.s.ReadEvents().QueryRow("SELECT summary FROM events WHERE kind = ? AND download_id = ? ORDER BY id DESC LIMIT 1", kind, id).Scan(&said); err != nil {
		t.Fatalf("no %s in History: %v", kind, err)
	}
	return said
}

func TestClearFinishedRemovesAPluginsOwnType(t *testing.T) {
	w, m, id, spy := ownTypeDownload(t)
	m.ClearFinished(context.Background(), id)
	if len(spy.removed) != 1 || spy.removed[0] != "slsk-1|files" {
		t.Fatalf("removed %v", spy.removed)
	}
	if said := clearSummary(t, w, "download_removed", id); !strings.Contains(said, "and its files") {
		t.Fatalf("said %q", said)
	}
	// The job is gone from the plugin's list; the finished download stays finished.
	spy.jobs = nil
	_, _ = m.SyncOnce(context.Background())
	if d := w.download(t, id); d.State != "finished" {
		t.Fatalf("download is %s after the clear", d.State)
	}
}

func TestClearFinishedLeavesAPluginsDownloadAlone(t *testing.T) {
	for name, q := range map[string]string{
		"switch off":     `UPDATE downloaders SET clear_finished = 0`,
		"read-only":      `UPDATE downloaders SET writable = 0`,
		"links":          `UPDATE downloaders SET path_map = '[{"theirs":"/remote","ours":"/data","link":true}]'`,
		"plugin torrent": `UPDATE downloaders SET adapter = 'plugin-torrent', protocol = 'torrent'`,
		"other adapter":  `UPDATE downloaders SET adapter = 'holyarrs-soulseek'`,
	} {
		t.Run(name, func(t *testing.T) {
			w, m, id, spy := ownTypeDownload(t)
			if err := execSQL(w, q); err != nil {
				t.Fatal(err)
			}
			m.ClearFinished(context.Background(), id)
			if len(spy.removed) != 0 {
				t.Fatalf("removed %v", spy.removed)
			}
		})
	}
}

// Files in a Library folder, or that another job uses, stay; only the job goes.
func TestClearFinishedKeepsAPluginsFilesStillInUse(t *testing.T) {
	cases := map[string]func(t *testing.T, w *world, spy *ownTypeSpy){
		"in a Library folder": func(t *testing.T, w *world, spy *ownTypeSpy) {
			var lib string
			if err := w.s.Read().QueryRow("SELECT path FROM library_folders WHERE stand_in = 0 LIMIT 1").Scan(&lib); err != nil {
				t.Fatal(err)
			}
			spy.jobs[0].ContentPath = filepath.Join(lib, "slsk-1")
		},
		"used by another job": func(_ *testing.T, _ *world, spy *ownTypeSpy) {
			spy.jobs = append(spy.jobs, Job{ID: "slsk-2", ContentPath: spy.jobs[0].ContentPath})
		},
		"place unknown": func(_ *testing.T, _ *world, spy *ownTypeSpy) { spy.jobs[0].ContentPath = "" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			w, m, id, spy := ownTypeDownload(t)
			change(t, w, spy)
			spy.jobs[0].Name, spy.jobs[0].SavePath = "", ""
			m.ClearFinished(context.Background(), id)
			if len(spy.removed) != 1 || spy.removed[0] != "slsk-1|keep" {
				t.Fatalf("removed %v", spy.removed)
			}
			if said := clearSummary(t, w, "download_removed", id); !strings.Contains(said, "its files were kept: ") {
				t.Fatalf("said %q", said)
			}
		})
	}
}

// A plugin that cannot delete files says so once and is not asked again.
func TestClearFinishedStopsWhenAPluginCannotDelete(t *testing.T) {
	w, m, id, spy := ownTypeDownload(t)
	now := time.Date(2026, 11, 11, 3, 0, 0, 0, time.UTC)
	m.Now = func() time.Time { return now }
	spy.err = errors.Join(ErrNotSupported)
	m.ClearFinished(context.Background(), id)
	if at, _ := clearWait(t, w, id); at.Valid {
		t.Fatal("still waiting to ask again")
	}
	now = now.Add(24 * time.Hour)
	_, _ = m.SyncOnce(context.Background())
	if n := countEvents(t, w, "download_not_removed", id); n != 1 {
		t.Fatalf("%d refusals in History, want 1", n)
	}
}

// A plugin that is down is asked again later, and nothing is removed unchecked.
func TestClearFinishedAsksAPluginAgainLater(t *testing.T) {
	w, m, id, spy := ownTypeDownload(t)
	now := time.Date(2026, 11, 11, 3, 0, 0, 0, time.UTC)
	m.Now = func() time.Time { return now }
	spy.listErr = context.DeadlineExceeded
	m.ClearFinished(context.Background(), id)
	if at, tries := clearWait(t, w, id); !at.Valid || tries != 1 || len(spy.removed) != 0 {
		t.Fatalf("waiting %v after %d tries, removed %v", at.Valid, tries, spy.removed)
	}
	spy.listErr = nil
	now = now.Add(time.Hour)
	_, _ = m.SyncOnce(context.Background())
	if len(spy.removed) != 1 {
		t.Fatalf("removed %v", spy.removed)
	}
}

// A job the plugin no longer has ends the clear without a History line.
func TestClearFinishedPluginJobAlreadyGone(t *testing.T) {
	w, m, id, spy := ownTypeDownload(t)
	spy.jobs = nil
	m.ClearFinished(context.Background(), id)
	if at, _ := clearWait(t, w, id); at.Valid || len(spy.removed) != 0 || countEvents(t, w, "download_removed", id) != 0 {
		t.Fatalf("waiting %v, removed %v", at.Valid, spy.removed)
	}
}
