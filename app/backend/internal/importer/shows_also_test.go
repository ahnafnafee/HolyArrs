package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// pickedByHand is a download a person picked from episode 1's slot, with the
// show's other episodes wanted.
func pickedByHand(t *testing.T, files ...string) showWorld {
	t.Helper()
	w := showSetup(t, []int{1}, files...)
	chosenByHand(t, w)
	return w
}

// chosenByHand is what the app records when a person picks a release; the
// send itself is a system job.
func chosenByHand(t *testing.T, w showWorld) {
	t.Helper()
	if err := w.s.AddEvent(context.Background(), &domain.Event{Actor: domain.System, Kind: "release_chosen_by_hand",
		Summary: "Chosen by hand", Data: map[string]any{"release_id": w.relID}}); err != nil {
		t.Fatal(err)
	}
}

func alsoExec(t *testing.T, w showWorld, q string, args ...any) {
	t.Helper()
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(q, args...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func alsoImport(t *testing.T, w showWorld) []int64 {
	t.Helper()
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	var d domain.Download
	ids := []int64{}
	rows, err := w.s.Read().Query("SELECT value FROM downloads, json_each(slot_ids) WHERE downloads.id = ?", w.dlID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := rows.Scan(&d.ID); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
	}
	return ids
}

func TestAlsoWantedPackPickedFromOneEpisode(t *testing.T) {
	w := pickedByHand(t, ep(1), ep(2), ep(3), ep(4))
	ids := alsoImport(t, w)
	if len(ids) != 4 {
		t.Fatalf("slot_ids %v", ids)
	}
	for n := 1; n <= 4; n++ {
		if sl := w.slot(t, n); sl.FileID == nil || sl.ActiveDownloadID != nil {
			t.Errorf("E%d %+v", n, sl)
		}
	}
}

func TestAlsoWantedLeavesOthersAlone(t *testing.T) {
	for name, change := range map[string]string{
		"not followed":    "UPDATE slots SET keep_up_to_date = 0 WHERE id = ?",
		"not wanted":      "UPDATE slots SET state = 'not_out_yet' WHERE id = ?",
		"turned down":     `UPDATE releases SET verdict = json_object('turned_down_slot_ids', json_array(?))`,
		"has a file":      `UPDATE slots SET file_id = (SELECT max(id) FROM files) WHERE id = ?`,
		"dropped":         "UPDATE items SET dropped_at = '2026-01-01T00:00:00Z' WHERE id = (SELECT item_id FROM slots WHERE id = ?)",
		"season not kept": "UPDATE items SET keep_up_to_date = 0 WHERE id = (SELECT item_id FROM slots WHERE id = ?)",
	} {
		t.Run(name, func(t *testing.T) {
			w := pickedByHand(t, ep(1), ep(2), ep(3))
			if name == "has a file" {
				write(t, filepath.Join(w.lib, "other.mkv"), 2048)
				if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
					_, err := database.Insert(tx, "files", &mediafiles.File{VersionID: w.vID, RelativePath: "other.mkv", SlotIDs: []int64{w.slots[2]}, State: "present", Origin: "found", PlacedBy: "copy", Role: "main"}, domain.System)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			alsoExec(t, w, change, w.slots[2])
			ids := alsoImport(t, w)
			if slices.Contains(ids, w.slots[2]) || !slices.Contains(ids, w.slots[3]) {
				t.Fatalf("slot_ids %v", ids)
			}
			if sl := w.slot(t, 2); sl.ActiveDownloadID != nil || name != "has a file" && sl.FileID != nil {
				t.Fatalf("E02 was filled: %+v", sl)
			}
		})
	}
}

// A slot another download is filling stays with it.
func TestAlsoWantedLeavesABusySlot(t *testing.T) {
	w := pickedByHand(t, ep(1), ep(2))
	alsoExec(t, w, `INSERT INTO downloads (downloader_id, external_id, slot_ids, state, progress, files_seen, save_path, started_by, created_at, created_by, updated_at, updated_by)
		SELECT downloader_id, 'other', json_array(?), 'downloading', 0, '[]', save_path, started_by, created_at, created_by, updated_at, updated_by FROM downloads`, w.slots[2])
	alsoExec(t, w, "UPDATE slots SET active_download_id = (SELECT max(id) FROM downloads) WHERE id = ?", w.slots[2])
	if ids := alsoImport(t, w); len(ids) != 1 || w.slot(t, 2).FileID != nil {
		t.Fatalf("slot_ids %v", ids)
	}
}

// The plugin that checks a download's files sees the joining ones too.
func TestAlsoWantedIsCheckedBeforeImport(t *testing.T) {
	w := pickedByHand(t, ep(1), ep(2), ep(3))
	files, _, _ := (&Importer{Store: w.s}).importable(context.Background(), w.dlID, []int64{w.slots[1]}, domain.System)
	if len(files) != 3 || w.slot(t, 2).State != mediafiles.SlotWanted {
		t.Fatalf("files %v", files)
	}
}

// A file that is not on disk (unticked in the Downloader) holds nothing back.
func TestAlsoWantedSkipsAFileNotThere(t *testing.T) {
	w := pickedByHand(t, ep(1), ep(2), ep(3))
	if err := os.Remove(filepath.Join(w.dl, packName, ep(2))); err != nil {
		t.Fatal(err)
	}
	if ids := alsoImport(t, w); slices.Contains(ids, w.slots[2]) || !slices.Contains(ids, w.slots[3]) || w.slot(t, 2).State != mediafiles.SlotWanted {
		t.Fatalf("slot_ids %v", ids)
	}
}

func TestAlsoWantedNeedsAFollowedShowAndVersion(t *testing.T) {
	for _, q := range []string{"UPDATE titles SET keep_up_to_date = 0", "UPDATE versions SET keep_up_to_date = 0"} {
		w := pickedByHand(t, ep(1), ep(2))
		alsoExec(t, w, q)
		if ids := alsoImport(t, w); len(ids) != 1 {
			t.Fatalf("%s: slot_ids %v", q, ids)
		}
	}
}

func TestAlsoWantedOnlyForAPersonsPick(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1), ep(2))
	if ids := alsoImport(t, w); len(ids) != 1 || w.slot(t, 2).State != mediafiles.SlotWanted {
		t.Fatalf("slot_ids %v", ids)
	}
}

// Nothing joins when no file is the picked episode by its own numbers.
func TestAlsoWantedNeedsThePickedEpisode(t *testing.T) {
	w := pickedByHand(t, ep(2), ep(3))
	ids := alsoImport(t, w)
	if len(ids) != 1 || w.slot(t, 2).FileID != nil || w.slot(t, 3).FileID != nil {
		t.Fatalf("slot_ids %v", ids)
	}
}

// Another Version of the show (4K beside HD) is not filled by this download.
func TestAlsoWantedStaysInItsVersion(t *testing.T) {
	w := pickedByHand(t, ep(1), ep(2))
	alsoExec(t, w, `INSERT INTO versions (title_id, label, pick_rules_id, library_folder_id, folder_name, is_main, keep_up_to_date, created_at, created_by, updated_at, updated_by)
		SELECT title_id, '4K', pick_rules_id, library_folder_id, folder_name || ' 4K', 0, 1, created_at, created_by, updated_at, updated_by FROM versions`)
	alsoExec(t, w, `INSERT INTO slots (item_id, version_id, state, created_at, created_by, updated_at, updated_by)
		SELECT item_id, (SELECT max(id) FROM versions), 'wanted', created_at, created_by, updated_at, updated_by FROM slots`)
	ids := alsoImport(t, w)
	if len(ids) != 2 || !slices.Contains(ids, w.slots[2]) {
		t.Fatalf("slot_ids %v", ids)
	}
}

// An episode a search is looking for right now joins too: the search finds its
// Slot busy and picks nothing for it.
func TestAlsoWantedJoinsWhileSearching(t *testing.T) {
	w := pickedByHand(t, ep(1), ep(2))
	alsoExec(t, w, "UPDATE slots SET state = 'searching' WHERE id = ?", w.slots[2])
	if ids := alsoImport(t, w); len(ids) != 2 || !isPlaced(w.slot(t, 2)) {
		t.Fatalf("slot_ids %v, E02 %+v", ids, w.slot(t, 2))
	}
}

// One waiting for a release on purpose is left to it.
func TestAlsoWantedLeavesAHeldSlot(t *testing.T) {
	w := pickedByHand(t, ep(1), ep(2))
	alsoExec(t, w, "UPDATE slots SET state = 'held' WHERE id = ?", w.slots[2])
	if ids := alsoImport(t, w); len(ids) != 1 {
		t.Fatalf("slot_ids %v", ids)
	}
}

// The picked episodes came in while the torrent was still downloading: the
// others join once it is finished.
func TestAlsoWantedAfterAnEarlyImport(t *testing.T) {
	w := showSetup(t, []int{1, 2}, ep(1), ep(2), ep(3))
	chosenByHand(t, w)
	earlyDownload(t, w, "downloading", map[int]float64{1: 1, 2: 1, 3: 0.5})
	im := &Importer{Store: w.s}
	ctx := context.Background()
	if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if !isPlaced(w.slot(t, 1)) || !isPlaced(w.slot(t, 2)) || w.slot(t, 3).State != mediafiles.SlotWanted {
		t.Fatalf("early: %+v", w.slot(t, 3))
	}
	earlyDownload(t, w, "finished", map[int]float64{1: 1, 2: 1, 3: 1})
	told := 0
	im.OnImported = func(context.Context, int64) { told++ }
	first := *w.slot(t, 1).FileID
	if _, err := im.Import(ctx, w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if !isPlaced(w.slot(t, 3)) || *w.slot(t, 1).FileID != first || told != 1 {
		t.Fatalf("E03 %+v, told %d", w.slot(t, 3), told)
	}
	// Nothing is left to join, and nothing is placed twice.
	n := importCount(t, w)
	if _, err := im.Import(ctx, w.dlID, false, domain.System); err == nil || importCount(t, w) != n || *w.slot(t, 1).FileID != first {
		t.Fatalf("again: %v", err)
	}
}

// A quality below what the Version asks for is imported and a better copy is
// still looked for, as for the picked episode.
func TestAlsoWantedKeepsLookingForBetter(t *testing.T) {
	low := func(n int) string { return strings.Replace(ep(n), "1080p", "480p", 1) }
	w := pickedByHand(t, low(1), low(2))
	alsoExec(t, w, "UPDATE releases SET name = 'Copper.Valley.S01.480p.WEB.H264-HOLYARRS'")
	alsoImport(t, w)
	a, b := w.slot(t, 1), w.slot(t, 2)
	if b.FileID == nil || a.State != b.State || a.GoodEnough != b.GoodEnough {
		t.Fatalf("E01 %s %v, E02 %s %v", a.State, a.GoodEnough, b.State, b.GoodEnough)
	}
}

// alsoSeen sets each listed file's progress in the Downloader.
func alsoSeen(t *testing.T, w showWorld, progress map[int]float64) {
	t.Helper()
	var seen []domain.SeenFile
	for n := range 4 {
		if p, ok := progress[n+1]; ok {
			seen = append(seen, domain.SeenFile{Name: packName + "/" + ep(n+1), Size: 2048, Progress: p})
		}
	}
	raw, _ := json.Marshal(seen)
	alsoExec(t, w, "UPDATE downloads SET files_seen = ?", string(raw))
}

// Switched off half way, or set aside at full size before it began: the file
// looks whole on disk, and only the Downloader knows it is not.
func TestAlsoWantedLeavesAnUnfinishedFile(t *testing.T) {
	w := pickedByHand(t, ep(1), ep(2), ep(3), ep(4))
	alsoSeen(t, w, map[int]float64{1: 1, 2: 0.6, 3: 0, 4: 1})
	ids := alsoImport(t, w)
	if len(ids) != 2 || !isPlaced(w.slot(t, 1)) || !isPlaced(w.slot(t, 4)) || w.slot(t, 2).State != mediafiles.SlotWanted || w.slot(t, 3).State != mediafiles.SlotWanted {
		t.Fatalf("slot_ids %v", ids)
	}
}

// A share that is away, or a wrong folder: only the picked episode waits for
// it, the others keep being searched.
func TestAlsoWantedNeedsTheFolder(t *testing.T) {
	w := pickedByHand(t, ep(1), ep(2), ep(3))
	if err := os.RemoveAll(filepath.Join(w.dl, packName)); err != nil {
		t.Fatal(err)
	}
	alsoExec(t, w, "UPDATE downloads SET save_path = ?", filepath.Join(w.dl, "gone"))
	ids := alsoImport(t, w)
	if len(ids) != 1 || w.slot(t, 2).State != mediafiles.SlotWanted || w.slot(t, 3).State != mediafiles.SlotWanted {
		t.Fatalf("slot_ids %v, E02 %+v", ids, w.slot(t, 2))
	}
}

// With room for two, the picked episode is one of them wherever it stands.
func TestAlsoWantedPickedEpisodeGetsTheRoom(t *testing.T) {
	w := showSetup(t, []int{4}, ep(1), ep(2), ep(3), ep(4))
	chosenByHand(t, w)
	fakeDisk(t, 2*2048+100*mb)
	sameDiskOf = func(string, string) bool { return false }
	t.Cleanup(func() { sameDiskOf = sameDisk })
	alsoImport(t, w)
	if !isPlaced(w.slot(t, 4)) || !isPlaced(w.slot(t, 1)) || w.slot(t, 2).FileID != nil {
		t.Fatalf("E04 %+v", w.slot(t, 4))
	}
}

// An episode in Review after a search that found nothing gets its file too;
// one whose card is about a download of its own is left to it.
func TestAlsoWantedJoinsFromReview(t *testing.T) {
	w := pickedByHand(t, ep(1), ep(2), ep(3))
	alsoExec(t, w, "UPDATE slots SET state = 'needs_a_decision' WHERE id IN (?, ?)", w.slots[2], w.slots[3])
	alsoExec(t, w, `INSERT INTO downloads (downloader_id, external_id, slot_ids, state, progress, files_seen, save_path, started_by, created_at, created_by, updated_at, updated_by)
		SELECT downloader_id, 'other', json_array(?), 'finished', 1, '[]', save_path, started_by, created_at, created_by, updated_at, updated_by FROM downloads`, w.slots[3])
	alsoExec(t, w, "UPDATE slots SET active_download_id = (SELECT max(id) FROM downloads) WHERE id = ?", w.slots[3])
	var d domain.Download
	alsoImport(t, w)
	if err := database.Get(context.Background(), w.s.Read(), "downloads", w.dlID, &d); err != nil {
		t.Fatal(err)
	}
	if !isPlaced(w.slot(t, 2)) || w.slot(t, 3).State != mediafiles.SlotNeedsADecision || len(d.SlotIDs) != 2 {
		t.Fatalf("E02 %+v, E03 %+v, slots %v", w.slot(t, 2), w.slot(t, 3), d.SlotIDs)
	}
}

// Cleaned up while its import began: no Slot is tied to it any more.
func TestAlsoWantedNotAfterTheDownloadIsCleaned(t *testing.T) {
	w := pickedByHand(t, ep(1), ep(2))
	alsoExec(t, w, "UPDATE downloads SET state = 'cleaned'")
	joined, err := (&Importer{Store: w.s}).joinSlots(context.Background(), domain.Download{Meta: domain.Meta{ID: w.dlID}, ReleaseID: &w.relID}, []int64{w.slots[2]}, domain.System)
	if err != nil || len(joined) != 0 || w.slot(t, 2).State != mediafiles.SlotWanted {
		t.Fatalf("joined %v %v", joined, err)
	}
}

// A check plugin is not handed a Slot of the download that another one fills.
func TestAlsoWantedCheckLeavesItsOwnSettledSlot(t *testing.T) {
	w := showSetup(t, []int{1, 2}, ep(1), ep(2))
	alsoExec(t, w, "UPDATE slots SET state = 'wanted', active_download_id = NULL WHERE id = ?", w.slots[2])
	files, _, all := (&Importer{Store: w.s}).importable(context.Background(), w.dlID, []int64{w.slots[1]}, domain.System)
	if !all || len(files) != 1 {
		t.Fatalf("files %v", files)
	}
}

// An earlier pack for the episode failed, and the Slot still names it: that is
// no download any more. One that is still running, or finished, is.
func TestAlsoWantedAfterAFailedPack(t *testing.T) {
	for state, joins := range map[string]bool{"failed": true, "vanished": true, "cleaned": true, "downloading": false, "finished": false} {
		t.Run(state, func(t *testing.T) {
			w := pickedByHand(t, ep(1), ep(2))
			alsoExec(t, w, `INSERT INTO downloads (downloader_id, external_id, slot_ids, state, progress, files_seen, save_path, started_by, created_at, created_by, updated_at, updated_by)
				SELECT downloader_id, 'other', json_array(?), ?, 0, '[]', save_path, started_by, created_at, created_by, updated_at, updated_by FROM downloads`, w.slots[2], state)
			alsoExec(t, w, "UPDATE slots SET active_download_id = (SELECT max(id) FROM downloads) WHERE id = ?", w.slots[2])
			if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			if got := isPlaced(w.slot(t, 2)); got != joins {
				t.Fatalf("placed %v, want %v: %+v", got, joins, w.slot(t, 2))
			}
		})
	}
}
