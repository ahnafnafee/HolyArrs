package downloads

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// lastSeenComplete leaves the rig's download as the last sync before the removal
// saw it: at full progress, with its file list and save folder known.
func lastSeenComplete(t *testing.T, w *world, id int64, save string, files []domain.SeenFile) {
	t.Helper()
	b, err := json.Marshal(files)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET progress = 1, save_path = ?, files_seen = ? WHERE id = ?", save, string(b), id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, p string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Removed by the Downloader right as it finished (a seed ratio already met):
// the files are complete in the save folder, so the download finishes and goes
// to the import instead of vanishing.
func TestRemovedAtFinishWithFilesOnDiskImports(t *testing.T) {
	w, m := setup(t)
	id := grabbed(t, w, m)
	save := t.TempDir()
	writeFile(t, filepath.Join(save, "Dune.Part.Two", "Dune.Part.Two.mkv"), 64)
	lastSeenComplete(t, w, id, save, []domain.SeenFile{
		{Name: "Dune.Part.Two/Dune.Part.Two.mkv", Size: 64, Priority: 1},
		// Not on disk: a file the person chose not to download.
		{Name: "Dune.Part.Two/Sample/sample.mkv", Size: 8},
	})
	w.fake.drop(hash)
	missAll(w, m, missedSyncs)
	d := w.download(t, id)
	if d.State != "finished" || d.Progress != 1 || d.FinishedAt == nil || d.CleanedAt != nil {
		t.Fatalf("download %s progress %v finished %v cleaned %v", d.State, d.Progress, d.FinishedAt, d.CleanedAt)
	}
	if n := countEvents(t, w, "download_vanished", id); n != 0 {
		t.Fatalf("%d vanished events", n)
	}
}

// Anything short of complete files on disk is still a removal, as before.
func TestRemovedWithoutCompleteFilesStillVanishes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		progress bool
		onDisk   int
	}{
		{"not complete when last seen", false, 64},
		{"files gone", true, 0},
		{"file of another size", true, 32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, m := setup(t)
			id := grabbed(t, w, m)
			save := t.TempDir()
			if tc.onDisk > 0 {
				writeFile(t, filepath.Join(save, "Dune.Part.Two.mkv"), tc.onDisk)
			}
			lastSeenComplete(t, w, id, save, []domain.SeenFile{{Name: "Dune.Part.Two.mkv", Size: 64}})
			if !tc.progress {
				if err := execSQL(w, "UPDATE downloads SET progress = 0.98"); err != nil {
					t.Fatal(err)
				}
			}
			w.fake.drop(hash)
			missAll(w, m, missedSyncs)
			if d := w.download(t, id); d.State != "vanished" {
				t.Fatalf("download %s", d.State)
			}
		})
	}
}

func TestCompleteOnDiskNeverLeavesTheSaveFolder(t *testing.T) {
	save := t.TempDir()
	writeFile(t, filepath.Join(filepath.Dir(save), "outside.mkv"), 64)
	if filesComplete([]domain.SeenFile{{Name: "../outside.mkv", Size: 64}}, save, nil) {
		t.Fatal("read a file outside the save folder")
	}
	if _, ok := (&Manager{}).completeOnDisk(domain.Download{Progress: 1, SavePath: save, FilesSeen: []domain.SeenFile{{Name: "x.nzb", Size: 1}}}, domain.Downloader{Protocol: "usenet"}); ok {
		t.Fatal("usenet download taken for a torrent")
	}
}

func TestCompleteOnDiskNeedsTheDownloadItself(t *testing.T) {
	save := t.TempDir()
	writeFile(t, filepath.Join(save, "info.nfo"), 4)
	if filesComplete([]domain.SeenFile{{Name: "Movie.mkv", Size: 64, Priority: 1}, {Name: "info.nfo", Size: 4, Priority: 1}}, save, nil) {
		t.Fatal("a leftover .nfo finished the download")
	}
}

// A torrent whose only file has a scrambled name and no extension still
// counts as finished on disk when the file is a video inside (#2551).
func TestCompleteOnDiskExtensionlessVideo(t *testing.T) {
	save := t.TempDir()
	data, err := os.ReadFile("../mediafiles/testdata/intact.mkv")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(save, "fqtpWynRLEXuPhir"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if !filesComplete([]domain.SeenFile{{Name: "fqtpWynRLEXuPhir", Size: int64(len(data))}}, save, nil) {
		t.Fatal("the extensionless video did not count")
	}
	writeFile(t, filepath.Join(save, "README"), 4)
	if filesComplete([]domain.SeenFile{{Name: "README", Size: 4}}, save, nil) {
		t.Fatal("a text file without an extension finished the download")
	}
}
