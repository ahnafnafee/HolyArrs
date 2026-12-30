package downloads

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// seasonOf is sharedPack as season 1 of a show: the first episode downloads the
// torrent, the second is chosen for its own listing of it.
func seasonOf(t *testing.T) (w *world, m *Manager, first, second, secondRel int64) {
	t.Helper()
	grace := fileListGrace
	w, m, second, secondRel = sharedPack(t)
	fileListGrace = grace
	w.exec(t, `UPDATE titles SET name = 'Not a Stranger'`)
	w.exec(t, `UPDATE items SET numbers = json_object('season', 1, 'episode', 1) WHERE id = (SELECT item_id FROM slots WHERE id = ?)`, w.slotID)
	w.exec(t, `UPDATE items SET numbers = json_object('season', 1, 'episode', 4) WHERE id = (SELECT item_id FROM slots WHERE id = ?)`, second)
	first, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return w, m, first, second, secondRel
}

func (w *world) lists(t *testing.T, id int64, names ...string) {
	t.Helper()
	files := make([]string, len(names))
	for i, n := range names {
		files[i] = fmt.Sprintf(`{"name":%q,"size":%d,"progress":0.1,"priority":1}`, n, 1000+i)
	}
	w.setFiles(t, id, files)
}

func (w *world) setFiles(t *testing.T, id int64, files []string) {
	t.Helper()
	list := "["
	for i, f := range files {
		if i > 0 {
			list += ","
		}
		list += f
	}
	w.exec(t, "UPDATE downloads SET files_seen = ?, state = 'downloading' WHERE id = ?", list+"]", id)
}

const pack4 = "Not.A.Stranger.S01/Not.A.Stranger.S01E04.1080p.WEB-DL.mkv"

func wantJoined(t *testing.T, w *world, first, second, secondRel int64) {
	t.Helper()
	sl := slotByID(t, w, second)
	if sl.State != mediafiles.SlotDownloading || sl.ActiveDownloadID == nil || *sl.ActiveDownloadID != first || *sl.ChosenReleaseID != w.relID {
		t.Fatalf("the second episode did not join: %+v", sl)
	}
	if d := w.download(t, first); !slices.Equal(d.SlotIDs, []int64{w.slotID, second}) || w.countDownloads(t) != 1 || len(w.searched()) != 0 {
		t.Fatalf("download %+v, searched %v", d, w.searched())
	}
	var state string
	if err := w.s.Read().QueryRow("SELECT state FROM releases WHERE id = ?", secondRel).Scan(&state); err != nil || state != "passed_over" {
		t.Fatalf("the listing that was not sent is %s (%v)", state, err)
	}
}

// The reported case (#3237): one season pack listed once per episode. The
// episode joins the download that already fetches its file.
func TestJoinSharedPack(t *testing.T) {
	w, m, first, second, rel := seasonOf(t)
	w.lists(t, first, "Not.A.Stranger.S01/Not.A.Stranger.S01E01.1080p.WEB-DL.mkv", pack4)
	if !m.SharesTorrent(context.Background(), []int64{second}, hash) {
		t.Fatal("a search would not choose the torrent")
	}
	if err := m.HandleGrab(context.Background(), grabOf(second, rel, 1)); err != nil {
		t.Fatal(err)
	}
	wantJoined(t, w, first, second, rel)
}

// Everything that must not join is searched again, as before.
func TestJoinSharedLeavesAlone(t *testing.T) {
	const pack1 = "Not.A.Stranger.S01E01.1080p.WEB-DL.mkv"
	for name, change := range map[string]func(t *testing.T, w *world, first, second int64){
		"no file for it":      func(t *testing.T, w *world, first, _ int64) { w.lists(t, first, pack1) },
		"only a sample of it": func(t *testing.T, w *world, first, _ int64) { w.lists(t, first, pack1, "S01E04.txt") },
		"odd names":           func(t *testing.T, w *world, first, _ int64) { w.lists(t, first, "", "..", "4", "第四集.mkv") },
		"another season":      func(t *testing.T, w *world, first, _ int64) { w.lists(t, first, "Not.A.Stranger.S02E04.mkv") },
		"its file is switched off": func(t *testing.T, w *world, first, _ int64) {
			w.setFiles(t, first, []string{`{"name":"Not.A.Stranger.S01E01.mkv","size":5,"progress":0.1,"priority":1}`, `{"name":"Not.A.Stranger.S01E04.mkv","size":5,"progress":0,"priority":0}`})
		},
		"stalled": func(t *testing.T, w *world, first, _ int64) {
			w.lists(t, first, pack4)
			w.exec(t, "UPDATE downloads SET state = 'stalled' WHERE id = ?", first)
		},
		"paused": func(t *testing.T, w *world, first, _ int64) {
			w.lists(t, first, pack4)
			w.exec(t, "UPDATE downloads SET state = 'paused' WHERE id = ?", first)
		},
		"being removed": func(t *testing.T, w *world, first, _ int64) {
			w.lists(t, first, pack4)
			w.exec(t, "UPDATE downloads SET removal_pending = 1 WHERE id = ?", first)
		},
		"a few files at a time": func(t *testing.T, w *world, first, _ int64) {
			w.lists(t, first, pack4)
			w.exec(t, "UPDATE downloads SET pack_files = '[]' WHERE id = ?", first)
		},
		"turned down for it": func(t *testing.T, w *world, first, second int64) {
			w.lists(t, first, pack4)
			w.exec(t, "UPDATE releases SET verdict = json_set(COALESCE(verdict, '{}'), '$.turned_down_slot_ids', json_array(?)) WHERE id = ?", second, w.relID)
		},
		"no file list in time": func(t *testing.T, w *world, first, _ int64) {
			w.exec(t, "UPDATE downloads SET progress_at = '2020-01-01T00:00:00Z' WHERE id = ?", first)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, m, first, second, rel := seasonOf(t)
			change(t, w, first, second)
			if m.SharesTorrent(context.Background(), []int64{second}, hash) {
				t.Fatal("a search would choose the torrent again, and never end")
			}
			if err := m.HandleGrab(context.Background(), grabOf(second, rel, 1)); err != nil {
				t.Fatal(err)
			}
			wantFellBack(t, w, second, rel)
		})
	}
}

// An episode that has a file is never replaced by joining.
func TestJoinSharedNeverReplacesAFile(t *testing.T) {
	w, m, first, second, _ := seasonOf(t)
	w.lists(t, first, pack4)
	w.exec(t, `INSERT INTO files (slot_ids, version_id, relative_path, added_at, origin, placed_by, created_at, created_by, updated_at, updated_by)
		SELECT json_array(id), version_id, 'x.mkv', created_at, 'imported', 'copy', created_at, created_by, updated_at, updated_by FROM slots WHERE id = ?`, second)
	w.exec(t, "UPDATE slots SET file_id = (SELECT max(id) FROM files) WHERE id = ?", second)
	if m.SharesTorrent(context.Background(), []int64{second}, hash) || m.joinShared(context.Background(), second, 0, hash, domain.System) {
		t.Fatal("an episode with a file joined")
	}
}

// A new torrent has no file list yet: the episode waits for it, then joins.
func TestJoinSharedWaitsForTheFileList(t *testing.T) {
	w, m, first, second, rel := seasonOf(t)
	w.exec(t, "UPDATE releases SET info_hash = NULL, link_ref = ? WHERE id = ?", "magnet:?xt=urn:btih:"+hash, rel)
	r := grabOf(second, rel, 1)
	if err := m.HandleGrab(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if sl := slotByID(t, w, second); sl.State != mediafiles.SlotChosen || len(w.searched()) != 0 {
		t.Fatalf("it did not wait: %+v", sl)
	}
	// Kept while it waits, so the Indexer is not asked for the torrent each time.
	var kept string
	if err := w.s.Read().QueryRow("SELECT COALESCE(info_hash, '') FROM releases WHERE id = ?", rel).Scan(&kept); err != nil || kept != hash {
		t.Fatalf("the hash was not kept: %q (%v)", kept, err)
	}
	w.lists(t, first, pack4)
	if err := m.HandleGrab(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	wantJoined(t, w, first, second, rel)
}

// A download that ends from an older read takes the joined episode with it: it
// must not stay downloading for good.
func TestJoinSharedEndsWithTheDownload(t *testing.T) {
	for name, end := range map[string]func(ctx context.Context, m *Manager, dr domain.Downloader, old domain.Download){
		"failed": func(ctx context.Context, m *Manager, dr domain.Downloader, old domain.Download) {
			next := old
			next.State = "failed"
			m.failed(ctx, dr, old, next, m.settings(ctx), domain.System)
		},
		"removed": func(ctx context.Context, m *Manager, _ domain.Downloader, old domain.Download) {
			if _, err := m.RemoveSaid(ctx, old.ID, RemoveChoice{DeleteFiles: true}, domain.System, ""); err != nil {
				t.Error(err)
			}
		},
		"moved out": func(ctx context.Context, m *Manager, dr domain.Downloader, old domain.Download) {
			m.movedOut(ctx, dr, old)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, m, first, second, rel := seasonOf(t)
			letChange(t, m)
			ctx := context.Background()
			w.lists(t, first, pack4)
			old := w.download(t, first)
			if err := m.HandleGrab(ctx, grabOf(second, rel, 1)); err != nil {
				t.Fatal(err)
			}
			wantJoined(t, w, first, second, rel)
			end(ctx, m, w.downloader(t, old.DownloaderID), old)
			if d := w.download(t, first); isActive(d.State) || !slices.Contains(d.SlotIDs, second) {
				t.Fatalf("the download is %s with the episodes %v", d.State, d.SlotIDs)
			}
			if sl := slotByID(t, w, second); sl.State == mediafiles.SlotDownloading {
				t.Fatalf("the joined episode still reads as downloading: %+v", sl)
			}
		})
	}
}

// A pack that fails, is blocked or stalls counts against every joined episode:
// else each one's own listing would send the same torrent again.
func TestJoinSharedFailsForEveryEpisode(t *testing.T) {
	for _, reason := range []string{"dangerous files: x.exe", StallPrefix + " for 24 hours"} {
		t.Run(reason, func(t *testing.T) {
			w, m, first, second, rel := seasonOf(t)
			ctx := context.Background()
			w.exec(t, "UPDATE releases SET matched_slot_ids = json_array(?) WHERE id = ?", second, rel)
			w.exec(t, "UPDATE releases SET info_hash = NULL WHERE id = ?", w.relID)
			w.lists(t, first, pack4)
			if err := m.HandleGrab(ctx, grabOf(second, rel, 1)); err != nil {
				t.Fatal(err)
			}
			wantJoined(t, w, first, second, rel)
			next := w.download(t, first)
			next.State, next.StateReason = "failed", &reason
			m.failed(ctx, w.downloader(t, next.DownloaderID), w.download(t, first), next, m.settings(ctx), domain.System)
			var down, stalls int
			if err := w.s.Read().QueryRow(`SELECT (SELECT count(*) FROM releases, json_each(matched_slot_ids) j WHERE state = 'turned_down' AND lower(info_hash) = ? AND j.value = ?),
				(SELECT count(*) FROM release_stalls s JOIN releases r ON r.name = s.name WHERE r.id = ?)`, hash, second, rel).Scan(&down, &stalls); err != nil {
				t.Fatal(err)
			}
			if down+stalls != 1 {
				t.Fatalf("the joined episode would send the torrent again: turned down %d, stalls %d", down, stalls)
			}
		})
	}
}

// A torrent sent again starts afresh, so its file list is waited for again.
func TestJoinSharedWaitsAfterAResend(t *testing.T) {
	w, m, first, second, _ := seasonOf(t)
	w.exec(t, "UPDATE downloads SET created_at = '2020-01-01T00:00:00Z' WHERE id = ?", first)
	if !m.SharesTorrent(context.Background(), []int64{second}, hash) {
		t.Fatal("the file list was not waited for")
	}
}

// Several tries at once join the episode once.
func TestJoinSharedAtOnce(t *testing.T) {
	w, m, first, second, rel := seasonOf(t)
	w.lists(t, first, pack4)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() { _ = m.joinShared(context.Background(), second, rel, hash, domain.System) })
	}
	wg.Wait()
	wantJoined(t, w, first, second, rel)
}
