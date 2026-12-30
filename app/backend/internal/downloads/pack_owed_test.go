package downloads

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// A file is in the way of E01, E02 goes in, and the file of E03 has a name
// nothing can be read from, so E03 is wanted again. That file is in the
// download only. When E01 goes in later, the last import is done and says
// nothing about E03, so the download stays.
func TestCleanUpsKeepAPackThatOwesAnEpisode(t *testing.T) {
	const pack = "Copper.Valley.S01.1080p.WEB.H264-HOLYARRS"
	type kase struct {
		replace, delay bool
		e03            string // what happened to E03 since
		gone           bool
	}
	cases := map[string]kase{}
	for name, c := range map[string]kase{
		"nothing chosen yet": {}, "E01 replaced": {replace: true}, "E01 came in on a later try": {delay: true},
		"E03 has a file now":             {replace: true, e03: "state = 'in_library', file_id = (SELECT max(id) FROM files)", gone: true},
		"E03 is not wanted":              {replace: true, e03: "keep_up_to_date = 0", gone: true},
		"another download fills E03":     {replace: true, e03: "state = 'downloading', active_download_id = (SELECT max(id) FROM downloads)", gone: true},
		"another download of E03 failed": {replace: true, e03: "state = 'wanted', active_download_id = (SELECT max(id) FROM downloads)"},
		"the placed E02 was deleted":     {replace: true, e03: "deleted", gone: true},
	} {
		cases["torrent, "+name], cases["usenet, "+name] = c, c
	}
	for name, c := range cases {
		usenet := strings.HasPrefix(name, "usenet")
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			w, m, id, ids := packWorld(t)
			share, lib := t.TempDir(), t.TempDir()
			job := filepath.Join(share, "complete", pack)
			files := []string{"Copper.Valley.S01E01.1080p.WEB.H264-HOLYARRS.mkv", "Copper.Valley.S01E02.1080p.WEB.H264-HOLYARRS.mkv", "copper-finale-uncut.mkv"}
			seen := ""
			for n, sid := range ids {
				seen += fmt.Sprintf(`,{"name":"%s/%s","size":2048,"progress":1,"priority":1}`, pack, files[n])
				w.exec(t, "UPDATE items SET kind = 'episode', keep_up_to_date = 1, numbers = ? WHERE id = (SELECT item_id FROM slots WHERE id = ?)", fmt.Sprintf(`{"season":1,"episode":%d}`, n+1), sid)
				if n > 0 || !c.delay {
					putFile(t, filepath.Join(job, files[n]), 2048)
				}
			}
			w.exec(t, "UPDATE titles SET kind = 'show', name = 'Copper Valley', year = 2025")
			w.exec(t, "UPDATE library_folders SET kind = 'show', path = ?", lib)
			w.exec(t, "UPDATE releases SET name = ?", pack)
			w.exec(t, `UPDATE downloaders SET adapter = 'qbittorrent', protocol = 'torrent', writable = 1, after_import = 'remove', seed_goal = '{"ratio":2,"delete_files":true}', path_map = ?`, `[{"theirs":"/downloads","ours":`+jsonStr(share)+`}]`)
			w.exec(t, "UPDATE downloads SET state = 'finished', progress = 1, save_path = '/downloads/complete', files_seen = ? WHERE id = ?", "["+seen[1:]+"]", id)
			w.exec(t, `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('what_to_pick', 'import_size_floors', 'false', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')
				ON CONFLICT (grp, key) DO UPDATE SET value = excluded.value`)
			if usenet {
				w.exec(t, "UPDATE downloaders SET adapter = 'sabnzbd', protocol = 'usenet', after_import = 'leave', clear_finished = 1")
			}
			d := w.download(t, id)
			eng := &seedEngine{jobs: []Job{{ID: d.ExternalID, Category: "holyarrs", State: StateFinished, Progress: 1, Detail: "uploading", Ratio: 3, ContentPath: "/downloads/complete/" + pack}}}
			m.Engine = func(domain.Downloader) (Engine, error) { return eng, nil }
			m.Forget(d.DownloaderID)
			im := &importer.Importer{Store: w.s, OnImported: m.ClearFinished}
			m.OnFinished = func(ctx context.Context, id int64) {
				if _, err := im.Import(ctx, id, false, domain.System); err != nil {
					t.Errorf("import: %v", err)
				}
			}
			if !c.delay {
				plan, err := im.Import(ctx, id, true, domain.System)
				if err != nil {
					t.Fatal(err)
				}
				putFile(t, plan.Plan[0].TargetPath, 5)
			}
			m.OnFinished(ctx, id)
			if got := slotStates(t, w, ids); got[0] != "needs_a_decision" || got[1] != "in_library" || got[2] != "wanted" {
				t.Fatalf("after the import %v", got)
			}
			switch c.e03 {
			case "":
			case "deleted":
				// E03 went in, and later the Library file of E02 was deleted.
				w.exec(t, "UPDATE slots SET state = 'in_library', file_id = (SELECT max(id) FROM files) WHERE id = ?", ids[2])
				w.exec(t, "UPDATE slots SET state = 'wanted', file_id = NULL WHERE id = ?", ids[1])
			default:
				w.exec(t, `INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, slot_ids, external_id, state, started_by)
					SELECT created_at, created_by, updated_at, updated_by, downloader_id, slot_ids, 'other', 'downloading', started_by FROM downloads WHERE id = ?`, id)
				w.exec(t, "UPDATE slots SET "+c.e03+" WHERE id = ?", ids[2])
				if strings.HasSuffix(name, "failed") {
					w.exec(t, "UPDATE downloads SET state = 'failed' WHERE external_id = 'other'")
				}
			}
			if c.replace {
				if r, err := im.ReplaceTaken(ctx, ids[0], id, luis); err != nil || r.Outcome != "placed" {
					t.Fatalf("replace %+v %v", r, err)
				}
			}
			if c.delay {
				putFile(t, filepath.Join(job, files[0]), 2048)
				if err := m.importAgainWith(ctx, id, domain.System, importer.RetriesOnItsOwn); err != nil {
					t.Fatal(err)
				}
				if got := slotStates(t, w, ids); got[0] != "in_library" {
					t.Fatalf("after the later try %v", got)
				}
			}
			var states string
			_ = w.s.Read().QueryRow("SELECT group_concat(mode || ' ' || state, ', ') FROM (SELECT mode, state FROM imports WHERE download_id = ? ORDER BY id)", id).Scan(&states)
			t.Logf("imports: %s; episodes: %v", states, slotStates(t, w, ids))
			m.cleanSeeded(ctx)
			_, err := os.Stat(filepath.Join(job, files[2]))
			// Usenet jobs lose their files here, torrents in the client.
			if gone := len(eng.removed) != 0; gone != c.gone || usenet && (err != nil) != c.gone {
				t.Fatalf("asked the Downloader to remove %v (file of E03: %v), want it gone %v", eng.removed, err, c.gone)
			}
		})
	}
}
