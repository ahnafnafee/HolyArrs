package downloads

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Links count as files from the moment a path pair that places links is
// saved: the first Import again after it works, with no restart.
func TestSavingALinkPairFollowsLinksAtOnce(t *testing.T) {
	const env = "HOLYARRS_TEST_LINK_PAIR"
	kind := os.Getenv(env)
	if kind == "" {
		probe := t.TempDir()
		if err := os.Symlink(filepath.Join(probe, "a"), filepath.Join(probe, "b")); err != nil {
			t.Skip("symlinks not available:", err)
		}
		// One process per case: links once followed stay followed.
		for _, k := range []string{"movie", "episode", "added"} {
			t.Run(k, func(t *testing.T) {
				child := exec.Command(os.Args[0], "-test.run=^TestSavingALinkPairFollowsLinksAtOnce$")
				child.Env = append(os.Environ(), env+"="+k, "HOLYARRS_FOLLOW_LINKS=")
				if out, err := child.CombinedOutput(); err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
			})
		}
		return
	}

	ctx := context.Background()
	w, m := setup(t)
	root, lib, mount := t.TempDir(), t.TempDir(), t.TempDir()
	pair := []domain.PathMap{{Theirs: filepath.ToSlash(root), Ours: root, Link: true}}
	if kind == "added" {
		if _, err := Add(ctx, w.s, nil, Input{Name: "Second", Adapter: "qbittorrent", URL: "http://127.0.0.1:1", PathMap: pair}, luis); err != nil {
			t.Fatal(err)
		}
		if !importer.LinksFollowed() {
			t.Fatal("links are not followed after a Downloader with a link pair was added")
		}
		return
	}

	id := grabbed(t, w, m)
	name := "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS"
	if kind == "episode" {
		name = "Lab.Show.S01E02.1080p.WEB.H264-GRP"
		w.exec(t, `UPDATE library_folders SET kind = 'show'; UPDATE titles SET kind = 'show', name = 'Lab Show', sort_name = 'lab show', year = NULL; UPDATE items SET kind = 'episode', numbers = '{"season":1,"episode":2}'; UPDATE releases SET name = 'Lab.Show.S01E02.1080p.WEB.H264-GRP'`)
	}
	job, target := filepath.Join(root, name), filepath.Join(mount, name+".mkv")
	if err := os.MkdirAll(job, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(job, name+".mkv")); err != nil {
		t.Fatal(err)
	}
	w.exec(t, "UPDATE library_folders SET path = ?", lib)
	w.exec(t, "UPDATE downloaders SET adapter = 'sabnzbd', protocol = 'usenet'")
	w.exec(t, `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('what_to_pick', 'import_size_floors', 'false', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')
		ON CONFLICT (grp, key) DO UPDATE SET value = excluded.value`)
	w.exec(t, "UPDATE downloads SET state = 'finished', progress = 1, files_seen = '[]', save_path = ? WHERE id = ?", root, id)
	w.exec(t, "UPDATE slots SET state = 'needs_a_decision', last_reason = 'no file in the download matched this movie; match the files by hand', active_download_id = ? WHERE id = ?", id, w.slotID)
	useEngine(m, &jobEngine{job: Job{ID: hash, State: StateFinished, SavePath: root, ContentPath: job}})
	m.SavePath = root
	im := &importer.Importer{Store: w.s, SavePath: root}
	m.OnFinished = func(ctx context.Context, id int64) {
		if _, err := im.Import(ctx, id, false, domain.System); err != nil {
			t.Errorf("import: %v", err)
		}
	}

	d := w.downloader(t, w.download(t, id).DownloaderID)
	if _, err := Change(ctx, w.s, nil, d.ID, Input{Name: d.Name, Adapter: d.Adapter, URL: d.URL, PathMap: pair}, luis); err != nil {
		t.Fatal(err)
	}
	if err := m.ImportAgain(ctx, id, luis); err != nil {
		t.Fatal(err)
	}
	if sl := w.slot(t); sl.State != mediafiles.SlotInLibrary {
		why := ""
		if sl.LastReason != nil {
			why = *sl.LastReason
		}
		t.Fatalf("first Import again: slot %s, %s", sl.State, why)
	}
}
