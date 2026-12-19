package downloads

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The #1751 report on 1.4.1, through the Deluge adapter: a label with ratio 0
// removes the only torrent in it seconds after it finishes, while HolyArrs
// still follows another finished row there, so the next list is empty. The
// files are imported and the row ends once the import is done, without the
// hour an emptied list is held. Without the files, the hold stays.
func TestDelugeRatioRemovalEmptiesTheListAndImports(t *testing.T) {
	for _, tc := range []struct {
		name   string
		onDisk bool
		store  bool // read through the background reader, as on the reporter's server
	}{
		{"files there", true, true},
		{"files gone", false, true},
		{"files there, direct list", true, false},
		{"files gone, direct list", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			save := t.TempDir()
			f := &fakeDeluge{connected: true, labels: map[string]bool{"holyarrs": true}}
			tor := fakeDelugeTorrent("Downloading", 99.9)
			tor["label"], tor["save_path"], tor["eta"], tor["total_wanted"] = "holyarrs", filepath.ToSlash(save), float64(1), float64(64)
			tor["files"] = []any{map[string]any{"path": "Dune.mkv", "size": float64(64), "progress": 0.999}}
			f.torrents = map[string]map[string]any{hash: tor}
			url := startDeluge(t, f)
			eng := NewDeluge(url, f.password, nil)
			w, m, id := onEngine(t, "deluge", eng)
			ctx := context.Background()
			// Rows are stamped with the real clock; a snapshot must read after them.
			w.mu.Lock()
			w.clock = time.Now().UTC().Add(time.Second)
			w.mu.Unlock()
			var src *fakeSource
			if tc.store {
				src = newFakeSource()
				m.Sync = src
			}
			sync := func() {
				if src != nil {
					jobs, err := eng.List(ctx, "")
					if err != nil {
						t.Fatal(err)
					}
					items := map[string]Job{}
					for _, j := range jobs {
						items[j.ID] = j
					}
					src.set(SyncView{Fresh: true, ReadAt: w.now(), Items: items})
				}
				_, _ = m.SyncOnce(ctx)
			}
			o := w.download(t, id)
			o.ID, o.ExternalID, o.State, o.SlotIDs = 0, strings.Repeat("b", 40), "finished", []int64{}
			if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
				_, err := database.Insert(tx, "downloads", &o, domain.System)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			sync()
			if d := w.download(t, id); d.State != "downloading" || len(d.FilesSeen) != 1 {
				t.Fatalf("first sync: %s, %d files", d.State, len(d.FilesSeen))
			}
			if tc.onDisk {
				writeFile(t, filepath.Join(save, "Dune.mkv"), 64)
			}
			f.mu.Lock()
			delete(f.torrents, hash)
			f.mu.Unlock()
			w.advance(2 * time.Second)
			sync()
			for range missedSyncs {
				w.advance(missWindow)
				sync()
			}
			d := w.download(t, id)
			if !tc.onDisk {
				if d.State != "downloading" {
					t.Fatalf("state %s, want held as downloading", d.State)
				}
				return
			}
			if d.State != "finished" {
				t.Fatalf("state %s, want finished", d.State)
			}
			if !tc.store {
				// With nothing else active, a direct-list sync does not check finished rows.
				return
			}
			if err := execSQL(w, fmt.Sprintf(`INSERT INTO imports(created_at, created_by, updated_at, updated_by, download_id, from_path, kind, mode, state)
				VALUES ('t', '{}', 't', '{}', %d, '/data/downloads', 'movie', 'auto', 'done')`, id)); err != nil {
				t.Fatal(err)
			}
			w.advance(time.Minute)
			sync()
			if d := w.download(t, id); d.State != "cleaned" {
				t.Fatalf("after import: %s, want cleaned while the list is still empty", d.State)
			}
			if s := summaryOf(t, w, "download_vanished", id); s != "" {
				t.Fatalf("vanished event %q", s)
			}
		})
	}
}
