package downloads

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A real import from a folder of links (Decypharr), then Remove with its
// files: the Library file still opens (#3349).
func TestRemoveAfterRealLinkImport(t *testing.T) {
	const env = "HOLYARRS_TEST_REAL_LINK_IMPORT"
	for _, kind := range []string{"movie", "episode"} {
		t.Run(kind, func(t *testing.T) {
			// Following links is switched on for a whole process, so each runs in its own.
			if os.Getenv(env) != kind {
				child := exec.Command(os.Args[0], "-test.run=^TestRemoveAfterRealLinkImport$/^"+kind+"$", "-test.v")
				child.Env = append(os.Environ(), env+"="+kind)
				if out, err := child.CombinedOutput(); err != nil || !strings.Contains(string(out), "--- PASS") {
					t.Fatalf("%v\n%s", err, out)
				}
				return
			}
			ctx := context.Background()
			w, m := setup(t)
			id := grabbed(t, w, m)
			root, lib, mount := t.TempDir(), t.TempDir(), t.TempDir()
			name := "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS"
			if kind == "episode" {
				name = "Lab.Show.S01E02.1080p.WEB.H264-GRP"
				w.exec(t, `UPDATE library_folders SET kind = 'show'; UPDATE titles SET kind = 'show', name = 'Lab Show', sort_name = 'lab show', year = NULL; UPDATE items SET kind = 'episode', numbers = '{"season":1,"episode":2}'; UPDATE releases SET name = 'Lab.Show.S01E02.1080p.WEB.H264-GRP'`)
			}
			job, real := filepath.Join(root, name), filepath.Join(mount, name+".mkv")
			if err := os.MkdirAll(job, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(real, make([]byte, 2048), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(real, filepath.Join(job, name+".mkv")); err != nil {
				t.Skipf("no symlinks here: %v", err)
			}
			w.exec(t, "UPDATE library_folders SET path = ?", lib)
			w.exec(t, "UPDATE downloaders SET writable = 1, path_map = json_array(json_object('theirs', ?, 'ours', ?, 'link', json('true')))", root, root)
			w.exec(t, `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('what_to_pick', 'import_size_floors', 'false', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')
				ON CONFLICT (grp, key) DO UPDATE SET value = excluded.value`)
			w.exec(t, "UPDATE downloads SET state = 'finished', progress = 1, files_seen = ?, save_path = ? WHERE id = ?",
				`[{"name":"`+name+`/`+name+`.mkv","size":2048,"progress":1,"priority":1}]`, root, id)
			w.exec(t, "UPDATE slots SET state = 'importing', active_download_id = ? WHERE id = ?", id, w.slotID)
			dr := w.downloader(t, w.download(t, id).DownloaderID)
			if !domain.HasLinkPair(dr.PathMap) {
				t.Fatalf("no link pair: %+v", dr.PathMap)
			}
			eng := &diskEngine{seedEngine: &seedEngine{jobs: []Job{{ID: hash, State: StateFinished, Progress: 1, SavePath: root, ContentPath: job, Category: "holyarrs"}}}}
			useEngine(m, eng)
			importer.NoteLinkPairs([]domain.Downloader{dr})
			im := &importer.Importer{Store: w.s, SavePath: root}
			if _, err := im.Import(ctx, id, false, domain.System); err != nil {
				t.Fatal(err)
			}
			if sl := w.slot(t); sl.State != mediafiles.SlotInLibrary {
				t.Fatalf("slot %s, %v", sl.State, *sl.LastReason)
			}
			var rel string
			if err := w.s.Read().QueryRow("SELECT relative_path FROM files").Scan(&rel); err != nil {
				t.Fatal(err)
			}
			libFile := filepath.Join(lib, filepath.FromSlash(rel))
			if to, err := os.Readlink(libFile); err != nil || !domain.SameOrUnder(to, job) {
				t.Fatalf("not a link into the download: %q %v", to, err)
			}
			if err := m.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, luis, "luis"); err != nil {
				t.Fatal(err)
			}
			if len(eng.removed) != 1 || !strings.HasSuffix(eng.removed[0], "|keep") {
				t.Errorf("removed %v", eng.removed)
			}
			if b, err := os.ReadFile(libFile); err != nil || len(b) != 2048 {
				t.Fatalf("the Library file no longer opens: %v", err)
			}
		})
	}
}

// The link is where the import put it although HolyArrs lost track of the
// file, or the Library's drive is away and says nothing about the link.
func TestRemoveLinkedOutOfSight(t *testing.T) {
	for _, name := range []string{"slot gone", "file forgotten", "drive away", "empty mount point"} {
		t.Run(name, func(t *testing.T) {
			w, m, id, eng, _, libFile := linkedOnDisk(t)
			w.exec(t, `UPDATE imports SET plan = json_set(plan, '$[0].target_path', ?)`, libFile)
			lib := filepath.Dir(filepath.Dir(libFile))
			away := strings.Contains(name, "away") || strings.Contains(name, "empty")
			switch name {
			case "slot gone":
				w.exec(t, `UPDATE imports SET plan = json_set(plan, '$[0].target_slot_ids', json('[999999]'))`)
			case "file forgotten":
				w.exec(t, `UPDATE files SET state = 'gone'`)
			}
			if away {
				if err := os.Rename(lib, lib+"-away"); err != nil {
					t.Fatal(err)
				}
				if name == "empty mount point" {
					if err := os.Mkdir(lib, 0o755); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := m.Remove(context.Background(), id, RemoveChoice{DeleteFiles: true}, luis, "luis"); err != nil {
				t.Fatal(err)
			}
			if len(eng.removed) != 1 || eng.removed[0] != hash+"|keep" {
				t.Errorf("removed %v", eng.removed)
			}
			if away { // the drive is back
				_ = os.Remove(lib)
				if err := os.Rename(lib+"-away", lib); err != nil {
					t.Fatal(err)
				}
			}
			stillThere(t, libFile, name)
		})
	}
}

// A link the person deleted from a Library that is there holds nothing back.
func TestRemoveDeletedLinkDeletesTheFiles(t *testing.T) {
	w, m, id, eng, _, libFile := linkedOnDisk(t)
	w.exec(t, `UPDATE imports SET plan = json_set(plan, '$[0].target_path', ?)`, libFile)
	if err := os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(libFile)), "other.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(libFile); err != nil {
		t.Fatal(err)
	}
	if err := m.Remove(context.Background(), id, RemoveChoice{DeleteFiles: true}, luis, "luis"); err != nil {
		t.Fatal(err)
	}
	if len(eng.removed) != 1 || eng.removed[0] != hash+"|files" {
		t.Fatalf("removed %v", eng.removed)
	}
}

// SABnzbd is down while a running job is removed with its files: that waits for
// the next try and is not turned into "keep the files".
func TestRemoveRunningLinkPairJobWhileUnreachable(t *testing.T) {
	w, m, id, eng, _, _ := linkedOnDisk(t)
	w.exec(t, `UPDATE downloads SET state = 'downloading'`)
	w.exec(t, `UPDATE downloaders SET protocol = 'usenet', path_map = '[{"theirs":"/x","ours":"/x","link":true}]'`)
	eng.fail = errors.New("connection refused")
	useEngine(m, &unreachableEngine{eng})
	if err := m.Remove(context.Background(), id, RemoveChoice{DeleteFiles: true}, luis, "luis"); err != nil {
		t.Fatal(err)
	}
	var pending int
	if err := w.s.Read().QueryRow("SELECT removal_pending FROM downloads WHERE id = ?", id).Scan(&pending); err != nil || pending == 0 {
		t.Fatalf("removal_pending %d %v: the files would stay for good", pending, err)
	}
}

type unreachableEngine struct{ *diskEngine }

func (*unreachableEngine) Get(context.Context, string) (Job, error) {
	return Job{}, errors.New("connection refused")
}

// Removing many at once reads the imports once, not once for each.
func TestSharedKeepManyLinked(t *testing.T) {
	w, m, _, eng, _, _ := linkedOnDisk(t)
	var cols string
	if err := w.s.Read().QueryRow(`SELECT group_concat(name) FROM pragma_table_info('imports') WHERE name NOT IN ('id', 'plan')`).Scan(&cols); err != nil {
		t.Fatal(err)
	}
	w.exec(t, `WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM c WHERE x < 10000)
		INSERT INTO imports (plan, `+cols+`) SELECT json_set(plan, '$[0].source_file', '/elsewhere/' || x), `+cols+` FROM c, (SELECT * FROM imports ORDER BY id LIMIT 1)`)
	ids := []string{hash}
	for i := range 499 {
		j := eng.jobs[0]
		j.ID, j.ContentPath = fmt.Sprintf("%040d", i), fmt.Sprintf("/data/other/%d", i)
		eng.jobs = append(eng.jobs, j)
		ids = append(ids, j.ID)
	}
	start := time.Now()
	kept := m.sharedKeep(context.Background(), eng, domain.Downloader{Name: "Q", Protocol: "torrent"}, ids)
	// About a second; reading them again for each took a minute.
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("500 removals with 10,000 linked imports took %s", took)
	}
	if len(kept) != 1 || kept[hash] == "" {
		t.Fatalf("kept %v", kept)
	}
}
