package downloads

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// linkedOnDisk is doneOnDisk with a Library file that is a link to the
// download's file, as a path pair that places links makes it.
func linkedOnDisk(t *testing.T) (w *world, m *Manager, id int64, eng *diskEngine, dlFile, libFile string) {
	t.Helper()
	w, m, id, eng, dlFile, libFile = doneOnDisk(t, "none")
	if err := os.Symlink(dlFile, libFile); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	rel, err := filepath.Rel(filepath.Dir(filepath.Dir(libFile)), libFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		fmt.Sprintf(`INSERT INTO files (slot_ids, version_id, relative_path, added_at, origin, placed_by, state, created_at, created_by, updated_at, updated_by)
			VALUES ('[%d]', (SELECT version_id FROM slots WHERE id = %d), %s, '2026-01-01T00:00:00Z', 'imported', 'copy', 'present', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')`,
			w.slotID, w.slotID, jsonStr(filepath.ToSlash(rel))),
		fmt.Sprintf(`UPDATE imports SET plan = json_array(json_object('source_file', %s, 'target_slot_ids', json_array(%d))),
			result = '[{"outcome":"placed","placed_by":"copy","linked":true}]'`, jsonStr(dlFile), w.slotID),
		fmt.Sprintf(`UPDATE slots SET file_id = (SELECT MAX(id) FROM files), state = 'in_library' WHERE id = %d`, w.slotID),
	} {
		if err := execSQL(w, q); err != nil {
			t.Fatal(err)
		}
	}
	return w, m, id, eng, dlFile, libFile
}

// The Library file is a link into the download (#3349): the files stay
// although the person asked to delete them, and History says why. That holds
// for a file marked missing while a mount was away, one that fills no Slot any
// more, a track, a relative link, and a download that went back to running.
func TestRemoveLinkedLibraryKeepsTheFiles(t *testing.T) {
	for name, change := range map[string]string{
		"as placed":     "",
		"missing":       `UPDATE files SET state = 'missing'`,
		"unmatched":     `UPDATE slots SET file_id = NULL, state = 'wanted'`,
		"track":         `UPDATE items SET kind = 'track'`,
		"relative":      "",
		"running again": `UPDATE downloads SET state = 'downloading'`,
		"grabbed again": `UPDATE downloads SET slot_ids = '[]'`, // for another Version
	} {
		t.Run(name, func(t *testing.T) {
			w, m, id, eng, dlFile, libFile := linkedOnDisk(t)
			if change != "" {
				if err := execSQL(w, change); err != nil {
					t.Fatal(err)
				}
			}
			if name == "relative" {
				to, err := filepath.Rel(filepath.Dir(libFile), dlFile)
				if err == nil {
					err = os.Remove(libFile)
				}
				if err == nil {
					err = os.Symlink(to, libFile)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := m.Remove(context.Background(), id, RemoveChoice{DeleteFiles: true}, luis, "luis"); err != nil {
				t.Fatal(err)
			}
			if len(eng.removed) != 1 || eng.removed[0] != hash+"|keep" {
				t.Fatalf("removed %v", eng.removed)
			}
			stillThere(t, libFile, "linked, delete files on")
			if s := lastSummary(t, w, "download_removed", id); !strings.Contains(s, "its files were kept: a Library file is a link to them") {
				t.Fatalf("History %q", s)
			}
		})
	}
}

// Remove after seeding with "Also delete its files" keeps them too.
func TestSeedCleanupLinkedLibraryKeepsTheFiles(t *testing.T) {
	w, m, id, eng, _, libFile := linkedOnDisk(t)
	eng.jobs[0].Detail = "stoppedUP"
	for _, q := range []string{`UPDATE downloaders SET seed_goal = '{"delete_files":true}'`, `UPDATE downloads SET state = 'finished'`} {
		if err := execSQL(w, q); err != nil {
			t.Fatal(err)
		}
	}
	m.Forget(w.download(t, id).DownloaderID)
	m.cleanSeeded(context.Background())
	if len(eng.removed) != 1 || eng.removed[0] != hash+"|keep" {
		t.Fatalf("removed %v", eng.removed)
	}
	stillThere(t, libFile, "linked, after seeding")
}

// Once a better copy took the link's place, nothing needs the old download.
func TestRemoveDoneReplacedLinkDeletesTheFiles(t *testing.T) {
	_, m, id, eng, dlFile, libFile := linkedOnDisk(t)
	if err := os.Remove(libFile); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(libFile, []byte("the movie"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Remove(context.Background(), id, RemoveChoice{DeleteFiles: true}, luis, "luis"); err != nil {
		t.Fatal(err)
	}
	if len(eng.removed) != 1 || eng.removed[0] != hash+"|files" {
		t.Fatalf("removed %v", eng.removed)
	}
	if _, err := os.Stat(dlFile); !os.IsNotExist(err) {
		t.Fatalf("download file still there: %v", err)
	}
	stillThere(t, libFile, "replaced link")
}

// The torrent removed need not be the one that was imported: a cross-seed in
// the same request, the same client added twice, or a Usenet job. All hold the
// files the Library links to.
func TestSharedKeepLinkedFiles(t *testing.T) {
	_, m, id, eng, dlFile, _ := linkedOnDisk(t)
	twin := strings.Repeat("d", 40)
	j := eng.jobs[0]
	j.ID = twin
	eng.jobs = append(eng.jobs, j)
	ctx, ids := context.Background(), []string{hash, twin}
	want := "a Library file is a link to them"
	for name, dr := range map[string]domain.Downloader{
		"cross-seed":    {Name: "Q", Protocol: "torrent"},
		"another entry": {Name: "Q", Protocol: "torrent", Meta: domain.Meta{ID: id + 100}},
		"usenet":        {Name: "S", Protocol: "usenet", PathMap: []domain.PathMap{{Theirs: "/x", Ours: "/x", Link: true}}},
	} {
		if kept := m.sharedKeep(ctx, eng, dr, ids); kept[hash] != want || kept[twin] != want {
			t.Errorf("%s: %v", name, kept)
		}
	}
	// A download beside it that nothing links to still goes.
	eng.jobs[1].ContentPath = filepath.Dir(dlFile) + "-other"
	if kept := m.sharedKeep(ctx, eng, domain.Downloader{Name: "Q", Protocol: "torrent"}, ids); kept[twin] != "" {
		t.Errorf("unlinked download kept: %v", kept)
	}
}
