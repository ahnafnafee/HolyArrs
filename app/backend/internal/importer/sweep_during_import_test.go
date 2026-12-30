package importer

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// duringImport runs a function once, when the first Slot of an import is importing.
type duringImport struct{ run func() }

func (l *duringImport) Publish(topic string, data any) uint64 {
	m, _ := data.(map[string]any)
	if run := l.run; run != nil && topic == "slot" && m["state"] == mediafiles.SlotImporting {
		l.run = nil
		run()
	}
	return 0
}

// twoPacks is one show with two finished packs: E01 and E02 in the first
// (w.dlID), E03 and E04 in the second.
func twoPacks(t *testing.T) (w showWorld, second int64) {
	t.Helper()
	w = showSetup(t, []int{1, 2}, ep(1), ep(2))
	const name = "Copper.Valley.S01.Part2.1080p.WEB-GRP"
	var seen []domain.SeenFile
	for _, n := range []int{3, 4} {
		write(t, filepath.Join(w.dl, name, ep(n)), 2048)
		seen = append(seen, domain.SeenFile{Name: name + "/" + ep(n), Size: 2048})
	}
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		var d domain.Download
		if err := database.Get(context.Background(), tx, "downloads", w.dlID, &d); err != nil {
			return err
		}
		dl := &domain.Download{DownloaderID: d.DownloaderID, ReleaseID: d.ReleaseID, SlotIDs: []int64{w.slots[3], w.slots[4]}, ExternalID: "pack2", Progress: 1,
			State: "finished", FilesSeen: seen, SavePath: w.dl, StartedBy: domain.System}
		if _, err := database.Insert(tx, "downloads", dl, domain.System); err != nil {
			return err
		}
		second = dl.ID
		_, err := tx.Exec("UPDATE slots SET state = 'downloading', active_download_id = ? WHERE id IN (?, ?)", second, w.slots[3], w.slots[4])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return w, second
}

// The stranded-imports pass runs while a pack is importing and another one has just finished: it queues the
// second, leaves the first alone, and hands no episode at work to a person.
func TestSweeperLeavesAPackAtWorkWhileAnotherFinishes(t *testing.T) {
	for name, link := range map[string]string{
		"linked to its download": "",
		// An older Slot can have lost the link: only the download's own list names it.
		"link to its download lost": "UPDATE slots SET active_download_id = NULL WHERE state = 'importing'",
	} {
		t.Run(name, func(t *testing.T) {
			w, second := twoPacks(t)
			ctx := context.Background()
			q := jobs.New(w.s, jobs.Options{})
			if _, _, err := q.Enqueue(ctx, KindImport, &domain.Subject{Type: "download", ID: w.dlID}, nil, fmt.Sprintf("import:%d", w.dlID), domain.System); err != nil {
				t.Fatal(err)
			}
			if err := execSQL(w.s, "UPDATE jobs SET state = 'running'"); err != nil {
				t.Fatal(err)
			}
			swept := false
			im := &Importer{Store: w.s}
			im.Live = &duringImport{run: func() {
				swept = true
				if link != "" {
					if err := execSQL(w.s, link); err != nil {
						t.Error(err)
					}
				}
				for range 2 {
					// As the app does it: one key per download, so an import at work is not queued twice.
					if _, err := (&Importer{Store: w.s}).RequeueStranded(ctx, func(ctx context.Context, id int64) {
						if _, _, err := q.Enqueue(ctx, KindImport, &domain.Subject{Type: "download", ID: id}, nil, fmt.Sprintf("import:%d", id), domain.System); err != nil {
							t.Error(err)
						}
					}); err != nil {
						t.Error(err)
					}
					for id, want := range map[int64]string{w.dlID: "running", second: "queued"} {
						var got string
						if err := w.s.Read().QueryRow("SELECT group_concat(state) FROM jobs WHERE json_extract(subject, '$.id') = ?", id).Scan(&got); err != nil || got != want {
							t.Errorf("import jobs of download %d: %q %v, want one, %s", id, got, err, want)
						}
					}
				}
				for n, want := range map[int]mediafiles.SlotState{1: mediafiles.SlotImporting, 2: mediafiles.SlotImporting, 3: mediafiles.SlotDownloading, 4: mediafiles.SlotDownloading} {
					if sl := w.slot(t, n); sl.State != want {
						t.Errorf("E%d is %s (%s) after the pass, want %s", n, sl.State, ptrText(sl.LastReason), want)
					}
				}
			}}
			for _, id := range []int64{w.dlID, second} {
				if imp, err := im.Import(ctx, id, false, domain.System); err != nil || imp.State != "done" {
					t.Fatalf("import of %d: %+v %v", id, imp, err)
				}
			}
			if !swept {
				t.Fatal("the pass never ran during the import")
			}
			for n := 1; n <= 4; n++ {
				if sl := w.slot(t, n); !isPlaced(sl) {
					t.Errorf("E%d: %+v", n, sl)
				}
			}
		})
	}
}
