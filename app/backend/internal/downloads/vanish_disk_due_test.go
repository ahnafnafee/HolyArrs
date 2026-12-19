package downloads

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// lastSeenAt sets the download as the last sync saw it: progress p, an ETA of
// eta seconds, the progress clock at the rig's now.
func lastSeenAt(t *testing.T, w *world, id int64, p float64, eta int64) {
	t.Helper()
	d := w.download(t, id)
	now := w.clock
	d.Progress, d.ETA, d.ProgressAt = p, &eta, &now
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		return database.Update(tx, "downloads", &d, domain.System)
	}); err != nil {
		t.Fatal(err)
	}
}

// What a 2 s poll sees of a Deluge torrent removed at ratio 0 (lab, Deluge
// 2.2.0): it shows as seeding for about 2 s, then it is gone with its files
// left. The last sync before that often still saw it downloading.
func TestRemovedSoonAfterFinishIsImported(t *testing.T) {
	for _, tc := range []struct {
		name     string
		progress float64
		eta      int64
		files    []domain.SeenFile
		onDisk   map[string]int
		moveTo   bool          // the files are in the client's move-completed folder
		away     time.Duration // how long after the last sync the first miss came
		imported bool
	}{
		{"last seen at 97%, due in 5 s", 0.97, 5, []domain.SeenFile{{Name: "Dune.mkv", Size: 64}}, map[string]int{"Dune.mkv": 64}, false, 0, true},
		{"moved to the completed folder", 0.97, 5, []domain.SeenFile{{Name: "Dune/Dune.mkv", Size: 64}}, map[string]int{"Dune/Dune.mkv": 64}, true, 0, true},
		{"removed by hand halfway, files at full size", 0.5, 3600, []domain.SeenFile{{Name: "Dune.mkv", Size: 64}}, map[string]int{"Dune.mkv": 64}, false, 0, false},
		{"HolyArrs away an hour", 0.97, 5, []domain.SeenFile{{Name: "Dune.mkv", Size: 64}}, map[string]int{"Dune.mkv": 64}, false, time.Hour, false},
		{"no estimate", 0.97, 0, []domain.SeenFile{{Name: "Dune.mkv", Size: 64}}, map[string]int{"Dune.mkv": 64}, false, 0, false},
		{"only the nfo left", 1, 0, []domain.SeenFile{{Name: "R/Dune.mkv", Size: 64}, {Name: "R/Dune.nfo", Size: 8}}, map[string]int{"R/Dune.nfo": 8}, false, 0, false},
		{"skipped sample (qBittorrent priority 0)", 1, 0, []domain.SeenFile{{Name: "R/Dune.mkv", Size: 64, Priority: 1}, {Name: "R/sample.mkv", Size: 8}}, map[string]int{"R/Dune.mkv": 64}, false, 0, true},
		{"half moved: one file not in either folder", 1, 0, []domain.SeenFile{{Name: "S/e1.mkv", Size: 64}, {Name: "S/e2.mkv", Size: 64}}, map[string]int{"S/e1.mkv": 64}, false, 0, false},
		{"music album", 1, 0, []domain.SeenFile{{Name: "A/01.flac", Size: 64}, {Name: "A/cover.jpg", Size: 8}}, map[string]int{"A/01.flac": 64, "A/cover.jpg": 8}, false, 0, true},
		{"packed release", 1, 0, []domain.SeenFile{{Name: "R/r.rar", Size: 64}, {Name: "R/r.r00", Size: 64}}, map[string]int{"R/r.rar": 64, "R/r.r00": 64}, false, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, m := setup(t)
			id := grabbed(t, w, m)
			save, moved := t.TempDir(), t.TempDir()
			dir := save
			if tc.moveTo {
				dir = moved
			}
			for n, size := range tc.onDisk {
				writeFile(t, filepath.Join(dir, n), size)
			}
			lastSeenComplete(t, w, id, save, tc.files)
			lastSeenAt(t, w, id, tc.progress, tc.eta)
			w.fake.drop(hash)
			if tc.moveTo {
				m.noteMoveTo(id, moved)
			}
			// The first miss comes one sync (2 s) after the last sight, or after a gap.
			w.advance(2*time.Second + tc.away)
			_, _ = m.SyncOnce(context.Background())
			missAll(w, m, missedSyncs)
			d := w.download(t, id)
			w.mu.Lock()
			started := slices.Contains(w.finshed, id)
			w.mu.Unlock()
			if got := d.State == "finished" && started; got != tc.imported {
				t.Fatalf("state %s, import started %v; want imported %v", d.State, started, tc.imported)
			}
			if tc.imported && d.SavePath != dir {
				t.Fatalf("import reads %s, files are in %s", d.SavePath, dir)
			}
			if !tc.imported && d.State != "vanished" {
				t.Fatalf("state %s, want vanished", d.State)
			}
			if m.moveTarget(id) != "" {
				t.Fatal("move folder kept after the row ended")
			}
		})
	}
}

func TestDelugeJobKeepsMoveCompletedFolder(t *testing.T) {
	on := delugeTorrent{Name: "Dune", SavePath: "/downloads/incomplete", Progress: 50, MoveCompleted: true, MoveCompletedPath: "/downloads/complete"}
	if j := on.job("29be7bfa8759643f2d5dac9f94d516c3378696ed"); j.MoveTo != "/downloads/complete" {
		t.Fatalf("MoveTo %q", j.MoveTo)
	}
	off := on
	off.MoveCompleted = false
	if j := off.job("29be7bfa8759643f2d5dac9f94d516c3378696ed"); j.MoveTo != "" {
		t.Fatalf("MoveTo %q with move completed off", j.MoveTo)
	}
}

// Deluge with "move completed" says a torrent is finished while its files are
// still in the download folder, then moves them (lab, Deluge 2.2.0). The import
// waits for the move, as with qBittorrent's temporary folder, for moveWait.
func TestDelugeWaitsForTheMoveToFinish(t *testing.T) {
	now := float64(time.Now().Unix())
	base := delugeTorrent{Name: "Dune.mkv", SavePath: "/downloads/incomplete", Progress: 100, State: "Seeding", Finished: true,
		MoveCompleted: true, MoveCompletedPath: "/downloads/complete", CompletedTime: now}
	for _, tc := range []struct {
		name  string
		edit  func(*delugeTorrent)
		state string
	}{
		{"not moved yet", func(*delugeTorrent) {}, StateQueued},
		{"moved", func(x *delugeTorrent) { x.SavePath = "/downloads/complete/" }, StateFinished},
		{"Deluge clock ahead", func(x *delugeTorrent) { x.CompletedTime = now + 3600 }, StateFinished},
		{"move completed off", func(x *delugeTorrent) { x.MoveCompleted = false }, StateFinished},
		{"never moved in 15 minutes", func(x *delugeTorrent) { x.CompletedTime = now - 16*60 }, StateFinished},
		{"no finish time", func(x *delugeTorrent) { x.CompletedTime = 0 }, StateFinished},
		{"still downloading", func(x *delugeTorrent) { x.Progress, x.Finished, x.State = 50, false, "Downloading" }, StateDownloading},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := base
			tc.edit(&x)
			if j := x.job("29be7bfa8759643f2d5dac9f94d516c3378696ed"); j.State != tc.state {
				t.Fatalf("state %s, want %s", j.State, tc.state)
			}
		})
	}
}

// With another row followed on the same Downloader, removing the only torrent
// leaves an empty list, which is held for emptyListWait in case the client is
// starting. A torrent that was due and has its files is imported without that
// wait; one without them still waits.
func TestRemovedAtFinishFromAnEmptiedClientIsImported(t *testing.T) {
	for _, tc := range []struct {
		name   string
		onDisk bool
		state  string
	}{
		{"files there", true, "finished"},
		{"files gone", false, "downloading"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, m := setup(t)
			id := grabbed(t, w, m)
			other := w.download(t, id)
			other.ID, other.ExternalID, other.State, other.SlotIDs = 0, strings.Repeat("b", 40), "finished", []int64{}
			if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
				_, err := database.Insert(tx, "downloads", &other, domain.System)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			save := t.TempDir()
			if tc.onDisk {
				writeFile(t, filepath.Join(save, "Dune.mkv"), 64)
			}
			lastSeenComplete(t, w, id, save, []domain.SeenFile{{Name: "Dune.mkv", Size: 64}})
			lastSeenAt(t, w, id, 0.999, 1)
			w.fake.drop(hash)
			w.advance(2 * time.Second)
			_, _ = m.SyncOnce(context.Background())
			missAll(w, m, missedSyncs)
			if d := w.download(t, id); d.State != tc.state {
				t.Fatalf("state %s, want %s", d.State, tc.state)
			}
		})
	}
}
