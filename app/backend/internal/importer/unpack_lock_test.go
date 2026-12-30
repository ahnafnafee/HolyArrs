package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// packedMovie is the movie in an archive of four parts.
func packedMovie(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for i := 1; i <= 4; i++ {
		b, err := os.ReadFile(filepath.Join("unrar", "testdata", "rar5-compressed", fmt.Sprintf("Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS.part%02d.rar", i)))
		if err != nil {
			t.Fatal(err)
		}
		files[fmt.Sprintf("Rel/%s.part%02d.rar", relName, i)] = b
	}
	return files
}

// Other work on files goes on while an archive is unpacked. When it changes
// where the movie goes, the import stops and the next one uses the new place.
func TestUnpackLeavesTheFilesFree(t *testing.T) {
	const placed = "Dune - Part Two (2024)/Dune - Part Two (2024) 1080p WEB.mkv"
	for _, c := range []struct {
		name  string
		moved bool // the import has to start again
		query string
	}{
		{"nothing changed", false, ""},
		{"better copy", false, ""},
		{"path of the Library folder", true, "UPDATE library_folders SET path = ?"},
		{"folder of the movie", true, "UPDATE versions SET folder_name = ?"},
		{"look only", true, "UPDATE library_folders SET look_only = (? != '')"},
	} {
		t.Run(c.name, func(t *testing.T) {
			fakeDisk(t, 10<<30)
			w := packedWorld(t, packedMovie(t))
			if c.name == "better copy" { // the old file is at its place
				w, _, _ = upgradeWorld(t, relName, relName, "Dune.Part.Two.2024.720p.WEB.H264-OTHER")
				packDownload(t, w, packedMovie(t))
			}
			newLib, ctx := mediaTemp(t), context.Background()
			value := newLib
			if c.name == "folder of the movie" {
				value = "Dune 2"
			}
			real, tries := extractCompressed, 0
			t.Cleanup(func() { extractCompressed = real })
			extractCompressed = func(ctx context.Context, first, dest string, limit int64) error {
				if tries++; tries == 1 {
					wait, cancel := context.WithTimeout(ctx, 5*time.Second)
					defer cancel()
					unlock, err := w.s.LockFilesCtx(wait)
					if err != nil {
						t.Fatal("the files are held while the archive is unpacked")
					}
					defer unlock()
					if c.query != "" {
						if err := w.s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(c.query, value); return err }); err != nil {
							t.Fatal(err)
						}
					}
				}
				return real(ctx, first, dest, limit)
			}
			im := &Importer{Store: w.s}
			_, err := im.Import(ctx, w.dlID, false, domain.System)
			if c.moved != errors.Is(err, errChangedDuringUnpack) || !c.moved && err != nil {
				t.Fatalf("import: %v", err)
			}
			noLeftovers(t, w.dl)
			root, rel := w.lib, placed
			if c.moved {
				if entries, _ := os.ReadDir(w.lib); len(entries) > 0 {
					t.Fatalf("%d entries in the old place", len(entries))
				}
				_, err = im.Import(ctx, w.dlID, false, domain.System)
				switch c.name {
				case "look only":
					if !errors.Is(err, mediafiles.ErrLookOnly) {
						t.Fatalf("second import: %v", err)
					}
					return
				case "folder of the movie":
					rel = "Dune 2/Dune - Part Two (2024) 1080p WEB.mkv"
				default:
					root = newLib
				}
				if err != nil {
					t.Fatalf("second import: %v", err)
				}
			}
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A run was cut off with the old copy set aside, and the title is removed with
// its files kept while the next try unpacks: the movie keeps a file. The
// removal gets its turn before that try or after it, never in between.
func TestAnotherTryKeepsTheFilesToItself(t *testing.T) {
	removedWhileUnpacking(t, cutOffWorld(t))
}

// The same when the next try is of another download, after a new search.
func TestAnotherDownloadKeepsTheFilesToItself(t *testing.T) {
	w := cutOffWorld(t)
	removedWhileUnpacking(t, searchedAgain(t, w, w.slotID))
}

// The same when the Slot let go of its file, because it was not at its place.
func TestASlotThatLetGoOfItsFileKeepsTheFilesToItself(t *testing.T) {
	w := cutOffWorld(t)
	file := *slotOf(t, w).FileID
	heldSQL(t, w, "UPDATE files SET state = 'missing'")
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := mediafiles.UnlinkMissingTx(context.Background(), tx, file, time.Now(), domain.System)
		return err
	}); err != nil || slotOf(t, w).FileID != nil {
		t.Fatalf("the Slot still has its file: %v", err)
	}
	removedWhileUnpacking(t, searchedAgain(t, w, w.slotID))
}

// The same when the next try is for another Version, which has no file yet.
func TestAnotherVersionKeepsTheFilesToItself(t *testing.T) {
	w := cutOffWorld(t)
	heldSQL(t, w, `INSERT INTO versions (title_id, label, pick_rules_id, library_folder_id, folder_name, created_at, created_by, updated_at, updated_by)
		SELECT title_id, 'Second', pick_rules_id, library_folder_id, 'Dune second', created_at, created_by, updated_at, updated_by FROM versions`)
	heldSQL(t, w, `INSERT INTO slots (item_id, version_id, state, created_at, created_by, updated_at, updated_by)
		SELECT item_id, (SELECT max(id) FROM versions), 'wanted', created_at, created_by, updated_at, updated_by FROM slots`)
	var second int64
	if err := w.s.Read().QueryRow("SELECT max(id) FROM slots").Scan(&second); err != nil {
		t.Fatal(err)
	}
	removedWhileUnpacking(t, searchedAgain(t, w, second))
}

// searchedAgain gives a Slot another finished download, the one to import next.
func searchedAgain(t *testing.T, w world, slotID int64) world {
	t.Helper()
	heldSQL(t, w, `INSERT INTO downloads (downloader_id, release_id, slot_ids, external_id, state, progress, files_seen, save_path, started_by, created_at, created_by, updated_at, updated_by)
		SELECT downloader_id, release_id, json_array(?), 'def', state, progress, files_seen, save_path, started_by, created_at, created_by, updated_at, updated_by FROM downloads`, slotID)
	heldSQL(t, w, "UPDATE slots SET state = 'downloading', active_download_id = (SELECT max(id) FROM downloads) WHERE id = ?", slotID)
	w.slotID = slotID
	w.dlID = *slotOf(t, w).ActiveDownloadID
	return w
}

// cutOffWorld has a packed movie whose import was cut off with the old copy set aside.
func cutOffWorld(t *testing.T) world {
	t.Helper()
	fakeDisk(t, 10<<30)
	w, _, _ := upgradeWorld(t, relName, relName, oldSameName)
	packDownload(t, w, packedMovie(t))
	cutShort(t, w, "held")
	if held := heldCopies(t, w); len(held) != 1 {
		t.Fatalf("set aside: %v", held)
	}
	return w
}

func removedWhileUnpacking(t *testing.T, w world) {
	t.Helper()
	remove := func(wait time.Duration) bool {
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		unlock, err := w.s.LockFilesCtx(ctx)
		if err != nil {
			return false
		}
		defer unlock()
		heldSQL(t, w, "UPDATE titles SET state = 'removed', keep_up_to_date = 0")
		heldSQL(t, w, "UPDATE slots SET state = 'removed', active_download_id = NULL")
		return true
	}
	real, tries, removed := extractCompressed, 0, false
	t.Cleanup(func() { extractCompressed = real })
	extractCompressed = func(ctx context.Context, first, dest string, limit int64) error {
		tries++
		removed = removed || remove(200*time.Millisecond)
		return real(ctx, first, dest, limit)
	}
	im := &Importer{Store: w.s}
	_, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil { // the Job goes on trying
		_, err = im.Import(context.Background(), w.dlID, false, domain.System)
	}
	if tries == 0 || !removed && !remove(5*time.Second) {
		t.Fatalf("unpacked %d times, title removed: %v", tries, removed)
	}
	if left, _ := filepath.Glob(filepath.Join(w.lib, "*", "*.mkv")); len(left) == 0 {
		t.Fatalf("the movie has no file any more, only %v; import: %v", heldCopies(t, w), err)
	}
}

// A Version stopped while its archive is unpacked does not go on looking for
// a better copy.
func TestVersionStoppedDuringUnpackStaysStopped(t *testing.T) {
	fakeDisk(t, 10<<30)
	w, _, _ := upgradeWorld(t, relName, relName, "")
	packDownload(t, w, packedMovie(t))
	heldSQL(t, w, "UPDATE pick_rules SET body = json_set(body, '$.good_enough_at', '1080p_bluray')")
	real := extractCompressed
	t.Cleanup(func() { extractCompressed = real })
	extractCompressed = func(ctx context.Context, first, dest string, limit int64) error {
		heldSQL(t, w, "UPDATE versions SET keep_up_to_date = 0")
		return real(ctx, first, dest, limit)
	}
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if sl := slotOf(t, w); sl.State != mediafiles.SlotInLibrary || sl.GoodEnough {
		t.Fatalf("slot %s, good enough %v", sl.State, sl.GoodEnough)
	}
}
