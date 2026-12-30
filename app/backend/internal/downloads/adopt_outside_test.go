package downloads

import (
	"context"
	"fmt"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// outsideWorld is a finished torrent added in qBittorrent itself, in the
// HolyArrs category and linked to the wanted movie.
func outsideWorld(t *testing.T, category string) (*world, *Manager, *fakeSource) {
	t.Helper()
	w, m := setup(t)
	name := "Dune.Part.Two.2024.1080p.WEB.H264-OTHER.mkv"
	w.fake.set(hash, map[string]any{"name": name, "category": category, "progress": 1.0, "state": "stalledUP", "save_path": "/data/downloads/complete"})
	w.fake.files[hash] = []map[string]any{{"name": name, "size": 29588180, "progress": 1.0}}
	src := &fakeSource{on: true, fallback: map[int64]bool{}, changed: make(chan struct{}),
		view: SyncView{Fresh: true, ReadAt: w.clock, Items: map[string]Job{hash: {ID: hash, Category: category, State: StateFinished, Progress: 1}}}}
	m.Sync = src
	exec41(t, w.s, `UPDATE slots SET state = 'wanted', chosen_release_id = NULL`)
	exec41(t, w.s, fmt.Sprintf(`INSERT INTO client_links (downloader_id, hash, name, state, title_id, slot_ids, covers, candidates, how, matched_at)
		SELECT 1, '%s', '%s', 'linked', id, '[%d]', '', '[]', 'auto', '' FROM titles`, hash, name, w.slotID))
	return w, m, src
}

func autoImportOn(t *testing.T, w *world) {
	exec41(t, w.s, `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('links', 'downloads_auto_import', 'true', '', '{}', '', '{}')`)
}

func downloadCount(t *testing.T, w *world) (n int) {
	t.Helper()
	if err := w.s.Read().QueryRow("SELECT COUNT(*) FROM downloads").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOutsideTorrentIsImportedWhenOptedIn(t *testing.T) {
	w, m, _ := outsideWorld(t, "holyarrs")
	ctx := context.Background()
	if _, err := m.SyncOnce(ctx); err != nil || downloadCount(t, w) != 0 {
		t.Fatalf("off by default: %d downloads, %v", downloadCount(t, w), err)
	}
	autoImportOn(t, w)
	if _, err := m.SyncOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.finshed) != 1 {
		t.Fatalf("OnFinished %v", w.finshed)
	}
	d := w.download(t, w.finshed[0])
	if d.State != "finished" || d.ReleaseID != nil || d.ExternalID != hash || d.SavePath != "/data/downloads/complete" || len(d.FilesSeen) != 1 {
		t.Fatalf("download %+v", d)
	}
	if sl := w.slot(t); sl.State != mediafiles.SlotDownloading || sl.ActiveDownloadID == nil || *sl.ActiveDownloadID != d.ID {
		t.Fatalf("slot %+v", sl)
	}
	w.clock = w.clock.Add(time.Hour)
	if _, err := m.SyncOnce(ctx); err != nil || downloadCount(t, w) != 1 || len(w.finshed) != 1 {
		t.Fatalf("taken twice: %d %v %v", downloadCount(t, w), w.finshed, err)
	}
	if len(w.fake.deleted) != 0 || len(w.fake.added) != 0 {
		t.Fatalf("the client was changed: deleted %v added %v", w.fake.deleted, w.fake.added)
	}
}

func TestOutsideTorrentIsLeftAlone(t *testing.T) {
	for name, c := range map[string]struct {
		category string
		change   func(t *testing.T, w *world, src *fakeSource)
	}{
		"another app's category": {category: "radarr"},
		"no category":            {category: ""},
		"still downloading": {category: "holyarrs", change: func(_ *testing.T, _ *world, src *fakeSource) {
			src.view.Items[hash] = Job{ID: hash, Category: "holyarrs", State: StateDownloading, Progress: 0.5}
		}},
		"left there by the person": {category: "holyarrs", change: func(t *testing.T, w *world, _ *fakeSource) {
			exec41(t, w.s, `INSERT INTO dl_items (downloader_id, key, last_change_at, hidden_at) VALUES (1, upper('`+hash+`'), 't', 't')`)
		}},
		"a copy is already there": {category: "holyarrs", change: func(t *testing.T, w *world, _ *fakeSource) {
			exec41(t, w.s, `UPDATE slots SET state = 'in_library'`)
		}},
		"a Look only folder": {category: "holyarrs", change: func(t *testing.T, w *world, _ *fakeSource) {
			exec41(t, w.s, `UPDATE library_folders SET look_only = 1`)
		}},
		"Hands-off mode": {category: "holyarrs", change: func(t *testing.T, w *world, _ *fakeSource) {
			if err := parts.SetHandsOff(context.Background(), w.s, nil, true, domain.System); err != nil {
				t.Fatal(err)
			}
		}},
		"an unsure match": {category: "holyarrs", change: func(t *testing.T, w *world, _ *fakeSource) {
			exec41(t, w.s, `UPDATE client_links SET state = 'unsure', title_id = NULL`)
		}},
		"a disabled Downloader": {category: "holyarrs", change: func(t *testing.T, w *world, _ *fakeSource) {
			exec41(t, w.s, `UPDATE downloaders SET state = 'disabled'`)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w, m, src := outsideWorld(t, c.category)
			autoImportOn(t, w)
			if c.change != nil {
				c.change(t, w, src)
			}
			m.adoptOutside(context.Background())
			if downloadCount(t, w) != 0 || len(w.finshed) != 0 {
				t.Fatalf("taken in: %d downloads, %v", downloadCount(t, w), w.finshed)
			}
		})
	}
}

// A season pack fills only the episodes the Library does not have.
func TestOutsidePackTakesOnlyEmptyEpisodes(t *testing.T) {
	w, m, _ := outsideWorld(t, "holyarrs")
	autoImportOn(t, w)
	exec41(t, w.s, `INSERT INTO items (title_id, kind, created_at, created_by, updated_at, updated_by) SELECT title_id, kind, created_at, created_by, updated_at, updated_by FROM items LIMIT 1`)
	exec41(t, w.s, `INSERT INTO slots (item_id, version_id, state, created_at, created_by, updated_at, updated_by)
		SELECT (SELECT MAX(id) FROM items), version_id, 'in_library', created_at, created_by, updated_at, updated_by FROM slots LIMIT 1`)
	exec41(t, w.s, `UPDATE client_links SET slot_ids = (SELECT json_group_array(id) FROM slots)`)
	m.adoptOutside(context.Background())
	if len(w.finshed) != 1 {
		t.Fatalf("OnFinished %v", w.finshed)
	}
	if d := w.download(t, w.finshed[0]); len(d.SlotIDs) != 1 || d.SlotIDs[0] != w.slotID {
		t.Fatalf("slots %v, want only %d", d.SlotIDs, w.slotID)
	}
}

// An episode listed after the match is still taken: the name is read again.
func TestOutsideEpisodeListedAfterMatch(t *testing.T) {
	w, m, _ := outsideWorld(t, "holyarrs")
	autoImportOn(t, w)
	exec41(t, w.s, `UPDATE titles SET kind = 'show'`)
	exec41(t, w.s, `UPDATE items SET kind = 'episode', numbers = '{"season":1,"episode":2}'`)
	exec41(t, w.s, `UPDATE client_links SET slot_ids = '[]', name = 'Dune.Part.Two.S01E02.1080p.WEB.H264-OTHER'`)
	m.adoptOutside(context.Background())
	if len(w.finshed) != 1 {
		t.Fatalf("OnFinished %v", w.finshed)
	}
	if d := w.download(t, w.finshed[0]); len(d.SlotIDs) != 1 || d.SlotIDs[0] != w.slotID {
		t.Fatalf("slots %v", d.SlotIDs)
	}
	// Another episode in the name only: nothing is taken.
	w2, m2, _ := outsideWorld(t, "holyarrs")
	autoImportOn(t, w2)
	exec41(t, w2.s, `UPDATE titles SET kind = 'show'`)
	exec41(t, w2.s, `UPDATE items SET kind = 'episode', numbers = '{"season":1,"episode":3}'`)
	exec41(t, w2.s, `UPDATE client_links SET slot_ids = '[]', name = 'Dune.Part.Two.S01E02.1080p.WEB.H264-OTHER'`)
	m2.adoptOutside(context.Background())
	if len(w2.finshed) != 0 {
		t.Fatalf("took an episode the torrent does not hold: %v", w2.finshed)
	}
}

// An outside torrent fills a wanted Slot whose last Download failed, never one
// whose Download still runs.
func TestOutsideTorrentFillsSlotAfterFailedDownload(t *testing.T) {
	for state, want := range map[string]bool{"failed": true, "vanished": true, "downloading": false} {
		t.Run(state, func(t *testing.T) {
			w, m, _ := outsideWorld(t, "holyarrs")
			autoImportOn(t, w)
			exec41(t, w.s, `INSERT INTO downloads (downloader_id, slot_ids, external_id, state, files_seen, started_by, created_at, created_by, updated_at, updated_by)
				VALUES (1, '[`+fmt.Sprint(w.slotID)+`]', 'old', '`+state+`', '[]', '{}', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), '{}', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), '{}')`)
			exec41(t, w.s, `UPDATE slots SET active_download_id = (SELECT max(id) FROM downloads)`)
			if _, err := m.SyncOnce(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := len(w.finshed) == 1; got != want {
				t.Fatalf("taken %v, want %v", w.finshed, want)
			}
		})
	}
}
