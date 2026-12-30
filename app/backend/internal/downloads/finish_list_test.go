package downloads

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// noFilesList lists its jobs without their files, as the real clients do.
type noFilesList struct{ *askEngine }

func (e noFilesList) List(ctx context.Context, category string) ([]Job, error) {
	jobs, err := e.askEngine.List(ctx, category)
	jobs = slices.Clone(jobs)
	for i := range jobs {
		jobs[i].Files = nil
	}
	return jobs, err
}

// A finished torrent whose file list can't be read waits for it, so a file
// switched off half way is never taken as whole from the disk.
func TestFinishedTorrentWaitsForItsFileList(t *testing.T) {
	list := []File{{Name: "a.mkv", Size: 9, Progress: 0.7}, {Name: "b.mkv", Size: 9, Progress: 1, Priority: 1}}
	for name, comes := range map[string]bool{"it comes": true, "it never comes": false} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "b.mkv"), make([]byte, 9), 0o644); err != nil {
				t.Fatal(err)
			}
			e := &askEngine{seedEngine: &seedEngine{jobs: []Job{{ID: hash, Category: "holyarrs", State: StateFinished, Progress: 1, Files: list, SavePath: root, ContentPath: filepath.Join(root, "b.mkv")}}}, getErr: errors.New("timed out")}
			w, m, id := onEngine(t, "deluge", noFilesList{e})
			m.SavePath = root
			ctx := context.Background()
			for range 3 {
				w.advance(listWait / 4)
				if n, _ := m.SyncOnce(ctx); n != 1 || w.download(t, id).State == "finished" {
					t.Fatalf("active %d, download %s without its file list", n, w.download(t, id).State)
				}
			}
			if comes {
				e.getErr = nil
			} else {
				w.advance(listWait)
			}
			_, _ = m.SyncOnce(ctx)
			d := w.download(t, id)
			if d.State != "finished" || len(m.noList) != 0 {
				t.Fatalf("download %s, still waiting %v", d.State, m.noList)
			}
			if comes && (len(d.FilesSeen) != 2 || d.FilesSeen[0].Priority != 0 || d.FilesSeen[0].Progress != 0.7 || d.FilesSeen[1].Priority != 1) {
				t.Fatalf("files %+v", d.FilesSeen)
			}
			if !comes && (len(d.FilesSeen) != 1 || d.FilesSeen[0].Name != "b.mkv") {
				t.Fatalf("files read from the disk %+v", d.FilesSeen)
			}
		})
	}
}

// Removed by the Downloader while its list was waited for, or not known to it
// any more: the finished files are still found on disk.
func TestTorrentRemovedWhileItsListIsWaitedFor(t *testing.T) {
	for name, getErr := range map[string]error{"no answer": errors.New("timed out"), "not found": ErrNotFound} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "b.mkv"), make([]byte, 9), 0o644); err != nil {
				t.Fatal(err)
			}
			e := &askEngine{seedEngine: &seedEngine{jobs: []Job{{ID: hash, Category: "holyarrs", State: StateFinished, Progress: 1, SavePath: root}}}, getErr: getErr}
			w, m, id := onEngine(t, "deluge", noFilesList{e})
			w.exec(t, `UPDATE downloads SET files_seen = json_array(json_object('name', 'b.mkv', 'size', 9, 'progress', 0.2, 'priority', 1)), progress = 0.2, eta = NULL WHERE id = ?`, id)
			_, _ = m.SyncOnce(context.Background())
			if got := w.download(t, id).State; (got == "finished") != (getErr == ErrNotFound) {
				t.Fatalf("download %s after %v", got, getErr)
			}
			w.advance(70 * time.Second)
			e.getErr, e.jobs = ErrNotFound, nil
			missAll(w, m, missedSyncs)
			if d := w.download(t, id); d.State != "finished" {
				t.Fatalf("download %s %v", d.State, d.StateReason)
			}
		})
	}
}

// wantOnOff checks a job of three files: on, switched off, and one the client
// says nothing about, which counts as on.
func wantOnOff(t *testing.T, j Job, err error) {
	t.Helper()
	if err != nil || len(j.Files) != 3 || j.Files[0].Priority != 1 || j.Files[1].Priority != 0 || j.Files[2].Priority != 1 {
		t.Fatalf("files %+v %v", j.Files, err)
	}
}

func TestTransmissionSaysWhichFilesAreOff(t *testing.T) {
	for name, off := range map[string]any{"legacy": false, "modern": false, "modern, a number": 0} {
		t.Run(name, func(t *testing.T) {
			modern := name != "legacy"
			c, f := newTransmissionHarness(t, modern)
			if _, err := c.engine.Add(context.Background(), c.release); err != nil {
				t.Fatal(err)
			}
			key := "fileStats"
			if modern {
				key = "file_stats"
			}
			f.mu.Lock()
			f.items[hash]["files"] = []any{map[string]any{"name": "a", "length": 100}, map[string]any{"name": "b", "length": 100}, map[string]any{"name": "c", "length": 100}}
			f.items[hash][key] = []any{map[string]any{"wanted": true}, map[string]any{"wanted": off}}
			f.mu.Unlock()
			j, err := c.engine.Get(context.Background(), hash)
			wantOnOff(t, j, err)
		})
	}
}

func TestDelugeSaysWhichFilesAreOff(t *testing.T) {
	torrent := fakeDelugeTorrent("Downloading", 25)
	torrent["files"] = []any{map[string]any{"path": "a", "size": 9.0, "priority": 4.0}, map[string]any{"path": "b", "size": 9.0, "priority": 0.0}, map[string]any{"path": "c", "size": 9.0}}
	f := &fakeDeluge{connected: true, torrents: map[string]map[string]any{delugeHash: torrent}}
	j, err := NewDeluge(startDeluge(t, f), "<deluge-test-password>", nil).Get(context.Background(), delugeHash)
	wantOnOff(t, j, err)
}

func TestRTorrentSaysWhichFilesAreOff(t *testing.T) {
	f := &fakeRTorrent{items: map[string]*rtItem{strings.ToUpper(rtHash): {name: "Show.S01", label: "tv", dir: "/downloads/Show.S01", multi: 1, open: 1, state: 1, size: 10,
		files: [][]any{{"a", int64(5), int64(1), int64(1), int64(2)}, {"b", int64(5), int64(0), int64(1), int64(0)}, {"c", int64(5), int64(0), int64(1)}}}}}
	j, err := NewRTorrent(startRTorrent(t, f), "", "", nil).Get(context.Background(), rtHash)
	wantOnOff(t, j, err)
}
