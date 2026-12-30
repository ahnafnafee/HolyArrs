package downloads

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// laterChecks runs what the next syncs do about removals and clears.
func laterChecks(w *world, m *Manager) {
	for range 3 {
		w.advance(2 * time.Hour)
		m.retryRemovals(context.Background())
		m.retryClears(context.Background())
	}
}

func waits(t *testing.T, m *Manager, id int64) (removal *int64, clearAt *string) {
	t.Helper()
	if err := m.Store.Read().QueryRow("SELECT removal_pending, clear_retry_at FROM downloads WHERE id = ?", id).Scan(&removal, &clearAt); err != nil {
		t.Fatal(err)
	}
	return removal, clearAt
}

// #3360: Leave it there stays left, at the next checks too, whatever the
// download was doing and whatever was already waiting for it.
func TestRemoveLeaveItThereAtLaterChecks(t *testing.T) {
	for _, row := range []string{
		`state = 'downloading'`,
		`state = 'seeding'`,
		`state = 'finished'`,
		`state = 'failed'`,
		`state = 'finished', removal_pending = 3`,
	} {
		t.Run(row, func(t *testing.T) {
			w, m, id, eng := seededDownload(t, "qbittorrent", `{}`, Job{Detail: "uploading", Ratio: 2})
			if err := execSQL(w, `UPDATE downloads SET `+row); err != nil {
				t.Fatal(err)
			}
			if err := m.Remove(context.Background(), id, RemoveChoice{InClient: InClientLeave, DeleteFiles: true}, luis, "luis"); err != nil {
				t.Fatal(err)
			}
			laterChecks(w, m)
			if r, c := waits(t, m, id); len(eng.removed) != 0 || r != nil || c != nil {
				t.Fatalf("removed %v, waiting %v %v", eng.removed, r, c)
			}
			if !hiddenKeys(context.Background(), m.Store.Read())[clientKey{w.download(t, id).DownloaderID, hash}] {
				t.Fatal("still listed in Downloads")
			}
			err := m.Remove(context.Background(), id, RemoveChoice{InClient: InClientRemove}, luis, "luis")
			if !errors.Is(err, ErrNotActive) {
				t.Fatalf("asked again: %v", err)
			}
		})
	}
}

// Removing without the files still works when the Downloader answers only later.
func TestRemoveKeepingFilesRetriedLater(t *testing.T) {
	w, m, id, se := seededDownload(t, "qbittorrent", `{}`, Job{Detail: "uploading"})
	eng := &diskEngine{seedEngine: se, fail: errors.New("down")}
	m.Engine = func(domain.Downloader) (Engine, error) { return eng, nil }
	if err := m.Remove(context.Background(), id, RemoveChoice{}, luis, "luis"); err != nil {
		t.Fatal(err)
	}
	eng.fail = nil
	laterChecks(w, m)
	if len(se.removed) != 1 || se.removed[0] != hash+"|keep" {
		t.Fatalf("removed %v", se.removed)
	}
}

// A Usenet job still waiting to be cleared after its import takes its files
// with it; a person who keeps them ends that wait too.
func TestRemoveLeaveEndsWaitingClear(t *testing.T) {
	for _, in := range []string{InClientLeave, "", InClientRemove} {
		t.Run("choice "+in, func(t *testing.T) {
			w, m, id, eng := seededDownload(t, "sabnzbd", `{}`, Job{})
			if err := execSQL(w, `UPDATE downloaders SET protocol = 'usenet', after_import = 'leave', clear_finished = 1`); err != nil {
				t.Fatal(err)
			}
			if err := execSQL(w, `UPDATE downloads SET state = 'finished', clear_retry_at = '2000-01-01T00:00:00Z', clear_tries = 1`); err != nil {
				t.Fatal(err)
			}
			m.Forget(w.download(t, id).DownloaderID)
			if err := m.Remove(context.Background(), id, RemoveChoice{InClient: in}, luis, "luis"); err != nil {
				t.Fatal(err)
			}
			asked := len(eng.removed)
			laterChecks(w, m)
			// A leftover video imported by hand asks for the clear again.
			m.ClearFinished(context.Background(), id)
			_, c := waits(t, m, id)
			switch in {
			case InClientRemove: // removed with files at once, as before
				if asked != 1 || eng.removed[0] != hash+"|files" {
					t.Fatalf("removed %v", eng.removed)
				}
			case InClientLeave:
				if len(eng.removed) != 0 || c != nil {
					t.Fatalf("removed %v, clear waits %v", eng.removed, c)
				}
			default: // keep files
				if len(eng.removed) != 1 || eng.removed[0] != hash+"|keep" || c != nil {
					t.Fatalf("removed %v, clear waits %v", eng.removed, c)
				}
			}
		})
	}
}

// A left torrent stays off Downloads for good; it does not come back a few
// minutes later as a torrent from outside. The other torrents stay listed.
func TestRemoveLeaveStaysOffDownloads(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotInLibrary, "seeding")
	exec41(t, x.s, "UPDATE downloaders SET writable = 1")
	exec41(t, x.s, "UPDATE downloads SET external_id = ?", fmt.Sprintf("%040x", 1))
	pointQB(t, x, qbList(t, outsideTorrents(3, 0)).URL)
	feedStore(t, x.dl)
	var id int64
	_ = x.s.Read().QueryRow("SELECT id FROM downloads").Scan(&id)
	if err := x.dl.Manager().Remove(context.Background(), id, RemoveChoice{InClient: InClientLeave}, luis, "luis"); err != nil {
		t.Fatal(err)
	}
	exec41(t, x.s, "UPDATE downloads SET cleaned_at = '2020-01-01T00:00:00Z'")
	feedStore(t, x.dl)
	v := view(t, x.srv.URL+"/api/v1/downloads/view")
	if v.OutsideTotal != 2 || len(v.Downloads) != 2 {
		t.Fatalf("%d outside, %d rows", v.OutsideTotal, len(v.Downloads))
	}
}

// Sent by HolyArrs later, a torrent once left there is followed and shown
// again: one HolyArrs had sent before, and one it never knew.
func TestRemoveLeaveThenSentAgainShows(t *testing.T) {
	for _, known := range []bool{true, false} {
		w, m := setup(t)
		ctx := context.Background()
		exec41(t, w.s, `UPDATE downloaders SET writable = 1`)
		if known {
			id := grabbed(t, w, m)
			if err := m.Remove(ctx, id, RemoveChoice{InClient: InClientLeave}, luis, "luis"); err != nil {
				t.Fatal(err)
			}
			exec41(t, w.s, `UPDATE slots SET state = 'chosen', active_download_id = NULL, chosen_release_id = ?`, w.relID)
		} else if err := m.HideItems(ctx, 1, []string{hash}); err != nil {
			t.Fatal(err)
		}
		if len(hiddenKeys(ctx, m.Store.Read())) != 1 {
			t.Fatal("not hidden first")
		}
		if _, err := m.Grab(ctx, w.slotID, w.relID, domain.System); err != nil {
			t.Fatal(err)
		}
		if h := hiddenKeys(ctx, m.Store.Read()); len(h) != 0 {
			t.Fatalf("known %v: still hidden %v", known, h)
		}
	}
}

// A better copy replaces the file of a left torrent: its category stays,
// while its cross-seed, which nobody let go of, moves as before.
func TestRemoveLeaveKeepsItsCategoryAfterAnUpgrade(t *testing.T) {
	const rel = "Dune (2024)/Dune.mkv"
	cross := strings.Repeat("b", 40)
	for name, forget := range map[string]string{"known import": "", "import history gone": "DELETE FROM imports"} {
		t.Run(name, func(t *testing.T) {
			w, m, id, _ := replacedDownload(t, rel)
			job := func(h, cat string) Job {
				return Job{ID: h, Name: "Dune.2024.2160p", Category: cat, ContentPath: "/data/dl/Dune.mkv", Size: 20 << 20,
					Files: []File{{Name: "Dune.mkv", Size: 20 << 20}}}
			}
			me := newMultiMoveEngine(job(hash, "holyarrs"), job(cross, "holyarrs.cross"))
			m.Engine = func(domain.Downloader) (Engine, error) { return me, nil }
			m.Forget(w.download(t, id).DownloaderID)
			if err := m.Remove(context.Background(), id, RemoveChoice{InClient: InClientLeave}, luis, "luis"); err != nil {
				t.Fatal(err)
			}
			if forget != "" {
				if err := execSQL(w, forget); err != nil {
					t.Fatal(err)
				}
			}
			m.MoveReplacedFiles(context.Background(), []ReplacedFile{{Root: replRoot, Rel: rel, Size: 20 << 20}})
			if len(me.moves) != 1 || me.moves[0] != cross+"|holyarrs-old" {
				t.Fatalf("moves %v", me.moves)
			}
		})
	}
}

// In a mixed selection an outside torrent is left too: hidden, running or
// not, and never removed.
func TestLeaveOutsideTorrentsOfWritableDownloader(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	exec41(t, x.s, "UPDATE downloaders SET writable = 1")
	running := fmt.Sprintf(`{"hash":"%040x","name":"Running","category":"linux","size":100,"progress":0.5,"state":"downloading","added_on":1700000009}`, 9)
	list := outsideTorrents(2, 0)
	pointQB(t, x, qbList(t, list[:len(list)-1]+","+running+"]").URL)
	feedStore(t, x.dl)
	var id int64
	_ = x.s.Read().QueryRow("SELECT id FROM downloaders LIMIT 1").Scan(&id)
	do(t, "POST", fmt.Sprintf("%s/api/v1/downloaders/%d/bulk", x.srv.URL, id), fmt.Sprintf(`{"action":"hide","hashes":["%040x","%040x"]}`, 1, 9), 200)
	if v := view(t, x.srv.URL+"/api/v1/downloads/view"); v.OutsideTotal != 1 {
		t.Fatalf("outside %d", v.OutsideTotal)
	}
	if len(x.deleted) != 0 {
		t.Fatalf("deleted %v", x.deleted)
	}
}

// A left torrent deleted in the client and added again shows again; one that
// only changes, or drops out for a moment, stays off Downloads.
func TestLeftTorrentAddedAgainShows(t *testing.T) {
	_, m := setup(t)
	ctx := context.Background()
	var dl int64
	_ = m.Store.Read().QueryRow("SELECT id FROM downloaders LIMIT 1").Scan(&dl)
	now := time.Now()
	write := func(w itemWrite) {
		t.Helper()
		now = now.Add(time.Hour)
		p := &persister{db: m.Store, now: func() time.Time { return now }, dirty: map[itemKey]itemWrite{{dl, hash}: w}, written: map[itemKey]time.Time{}, urgent: true}
		if err := p.flush(ctx); err != nil {
			t.Fatal(err)
		}
	}
	write(itemWrite{job: Job{ID: hash, Name: "Dune", AddedAt: 100}})
	if err := m.HideItems(ctx, dl, []string{hash}); err != nil {
		t.Fatal(err)
	}
	write(itemWrite{job: Job{ID: hash, Name: "Dune", AddedAt: 100, Uploaded: 5}})
	write(itemWrite{gone: true})
	write(itemWrite{job: Job{ID: hash, Name: "Dune", AddedAt: 100}})
	if len(hiddenKeys(ctx, m.Store.Read())) != 1 {
		t.Fatal("the same torrent came back to Downloads")
	}
	write(itemWrite{job: Job{ID: hash, Name: "Dune", AddedAt: 200}})
	if h := hiddenKeys(ctx, m.Store.Read()); len(h) != 0 {
		t.Fatalf("added again, still hidden: %v", h)
	}
}

// Only a left torrent keeps its category: one whose row ended another way,
// then added again by hand, moves after an upgrade as before.
func TestEndedButNotLeftStillMoves(t *testing.T) {
	const rel = "Dune (2024)/Dune.mkv"
	w, m, id, e := replacedDownload(t, rel)
	if err := execSQL(w, fmt.Sprintf("UPDATE downloads SET state = 'cleaned' WHERE id = %d", id)); err != nil {
		t.Fatal(err)
	}
	m.MoveReplaced(context.Background(), replRoot, rel)
	if len(e.moves) != 1 || e.moves[0] != hash+"|holyarrs-old" {
		t.Fatalf("moves %v", e.moves)
	}
}

// When it cannot be read which torrents were left there, none is moved.
func TestLeftUnreadableMovesNothing(t *testing.T) {
	const rel = "Dune (2024)/Dune.mkv"
	w, m, _, e := replacedDownload(t, rel)
	if err := execSQL(w, "ALTER TABLE dl_items RENAME TO dl_items_away"); err != nil {
		t.Fatal(err)
	}
	m.MoveReplaced(context.Background(), replRoot, rel)
	if len(e.moves) != 0 {
		t.Fatalf("moves %v", e.moves)
	}
}

// A client that gives no added time: gone for a moment it stays hidden, gone
// for longer it was added again and shows.
func TestLeftTorrentAddedAgainWithoutAddedTime(t *testing.T) {
	_, m := setup(t)
	ctx := context.Background()
	var dl int64
	_ = m.Store.Read().QueryRow("SELECT id FROM downloaders LIMIT 1").Scan(&dl)
	now := time.Now()
	p := &persister{db: m.Store, now: func() time.Time { return now }, dirty: map[itemKey]itemWrite{}, written: map[itemKey]time.Time{}}
	write := func(w itemWrite) {
		t.Helper()
		p.dirty[itemKey{dl, hash}], p.urgent = w, true
		if err := p.flush(ctx); err != nil {
			t.Fatal(err)
		}
	}
	job := itemWrite{job: Job{ID: hash, Name: "Dune"}}
	write(job)
	if err := m.HideItems(ctx, dl, []string{hash}); err != nil {
		t.Fatal(err)
	}
	for _, away := range []time.Duration{5 * time.Minute, 2 * time.Hour} {
		write(itemWrite{gone: true})
		now = now.Add(away)
		write(job)
		if hidden := len(hiddenKeys(ctx, m.Store.Read())) == 1; hidden != (away < hideKeeps) {
			t.Fatalf("away %v: hidden %v", away, hidden)
		}
		now = now.Add(time.Minute)
	}
}

// History says the job was left, not removed from the download app.
func TestRemoveLeaveHistorySaysLeft(t *testing.T) {
	for in, want := range map[string]string{InClientLeave: "1", InClientRemove: "0"} {
		w, m, id, _ := seededDownload(t, "qbittorrent", `{}`, Job{Detail: "uploading"})
		if err := m.Remove(context.Background(), id, RemoveChoice{InClient: in}, luis, "luis"); err != nil {
			t.Fatal(err)
		}
		var left string
		if err := w.s.ReadEvents().QueryRow("SELECT json_extract(data, '$.left') FROM events WHERE kind = 'download_removed' AND download_id = ?", id).Scan(&left); err != nil || left != want {
			t.Fatalf("%s: left %q %v", in, left, err)
		}
	}
}

// A job the Downloader no longer has is not "left there": nothing is hidden
// and History does not say so.
func TestLeaveOfAJobAlreadyGone(t *testing.T) {
	for name, there := range map[string]bool{"read as gone": false, "swept long ago": false, "sent after the last read": true, "sent again since": true, "still listed": true} {
		t.Run(name, func(t *testing.T) {
			w, m, id, _ := seededDownload(t, "qbittorrent", `{}`, Job{Detail: "uploading"})
			ctx := context.Background()
			exec41(t, w.s, `UPDATE downloads SET state = 'failed', started_at = '2020-01-01T00:00:00.000000000Z'`)
			v := SyncView{Fresh: true, Complete: true, ReadAt: w.clock, Items: map[string]Job{}}
			switch name {
			case "read as gone":
				exec41(t, w.s, `INSERT INTO dl_items (downloader_id, key, last_change_at, gone_at) VALUES (1, ?, 't', 't')`, hash)
			case "sent again since":
				exec41(t, w.s, `INSERT INTO dl_items (downloader_id, key, last_change_at, gone_at) VALUES (1, ?, 't', '2019-01-01T00:00:00.000000000Z')`, hash)
			case "sent after the last read":
				v.ReadAt = time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC)
			case "still listed":
				v.Items[strings.ToUpper(hash)] = Job{ID: hash}
			}
			m.Sync = &fakeSource{on: true, fallback: map[int64]bool{}, changed: make(chan struct{}), view: v}
			if err := m.Remove(ctx, id, RemoveChoice{InClient: InClientLeave}, luis, "luis"); err != nil {
				t.Fatal(err)
			}
			var left bool
			if err := w.s.ReadEvents().QueryRow("SELECT json_extract(data, '$.left') FROM events WHERE kind = 'download_removed' AND download_id = ?", id).Scan(&left); err != nil || left != there || len(hiddenKeys(ctx, m.Store.Read())) == 1 != there {
				t.Fatalf("left %v %v", left, err)
			}
		})
	}
}

// Left after an earlier Remove that still waits for the Downloader: that ends.
func TestHideEndsAWaitingRemoval(t *testing.T) {
	w, m, id, se := seededDownload(t, "qbittorrent", `{}`, Job{Detail: "uploading"})
	eng := &diskEngine{seedEngine: se, fail: errors.New("down")}
	m.Engine = func(domain.Downloader) (Engine, error) { return eng, nil }
	if err := m.Remove(context.Background(), id, RemoveChoice{}, luis, "luis"); err != nil {
		t.Fatal(err)
	}
	if r, _ := waits(t, m, id); r == nil {
		t.Fatal("no removal waits")
	}
	if err := m.HideItems(context.Background(), 1, []string{hash}); err != nil {
		t.Fatal(err)
	}
	eng.fail = nil
	laterChecks(w, m)
	if len(se.removed) != 0 {
		t.Fatalf("removed %v", se.removed)
	}
}

// A mark set before the reader ever stored the job: the job itself stays
// hidden, the same torrent added later shows.
func TestBareMarkThenAddedAgain(t *testing.T) {
	for _, later := range []bool{false, true} {
		_, m := setup(t)
		ctx := context.Background()
		if err := m.HideItems(ctx, 1, []string{hash}); err != nil {
			t.Fatal(err)
		}
		added := m.now().Add(-time.Hour)
		if later {
			added = m.now().Add(time.Hour)
		}
		p := &persister{db: m.Store, now: time.Now, dirty: map[itemKey]itemWrite{{1, hash}: {job: Job{ID: hash, Name: "Dune", AddedAt: added.Unix()}}}, written: map[itemKey]time.Time{}, urgent: true}
		if err := p.flush(ctx); err != nil {
			t.Fatal(err)
		}
		if hidden := len(hiddenKeys(ctx, m.Store.Read())) == 1; hidden == later {
			t.Fatalf("added later %v: hidden %v", later, hidden)
		}
	}
}

// An old finished download HolyArrs follows is listed as a client row. Left
// there in a mixed selection, its own row ends too, so neither its seeding
// rules nor a waiting clear remove it later.
func TestLeaveOldDownloadListedAsClientRow(t *testing.T) {
	for _, protocol := range []string{"torrent", "usenet"} {
		t.Run(protocol, func(t *testing.T) {
			w, m, id, eng := seededDownload(t, "qbittorrent", `{"delete_files":true}`, Job{Detail: "stoppedUP", Ratio: 0.3})
			ctx := context.Background()
			if protocol == "usenet" {
				exec41(t, w.s, `UPDATE downloaders SET protocol = 'usenet', after_import = 'leave', clear_finished = 1`)
				exec41(t, w.s, `UPDATE downloads SET clear_retry_at = '2000-01-01T00:00:00Z', clear_tries = 1`)
				m.Forget(1)
			}
			a := &Web{Store: w.s, Downloads: m, DLSync: &Sync{Store: &Store{}, DB: w.s}}
			a.DLSync.Store.Update(1, 0, eng.jobs, time.Now())
			r := httptest.NewRequest("POST", "/", nil)
			r = r.WithContext(webserver.ContextWith(r.Context(), webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Via: "session"}))
			rec := httptest.NewRecorder()
			a.hideItems(rec, r, 1, []string{hash})
			if rec.Code != 200 {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			laterChecks(w, m)
			m.cleanSeeded(ctx)
			if d := w.download(t, id); len(eng.removed) != 0 || d.State != "cleaned" || len(hiddenKeys(ctx, m.Store.Read())) != 1 {
				t.Fatalf("removed %v, state %s", eng.removed, d.State)
			}
		})
	}
}

// Added again right after it was left, a torrent is back on Downloads: by
// hand in HolyArrs while the client still has it, or deleted and added in the
// client itself. Until then it stays off.
func TestLeftTorrentAddedAgainIsListed(t *testing.T) {
	for _, how := range []string{"not added", "in HolyArrs", "in the client"} {
		t.Run(how, func(t *testing.T) {
			x := seed41(t, mediafiles.SlotInLibrary, "seeding")
			ctx := context.Background()
			one := fmt.Sprintf("%040x", 1)
			exec41(t, x.s, "UPDATE downloaders SET writable = 1")
			exec41(t, x.s, "UPDATE downloads SET external_id = ?", one)
			pointQB(t, x, qbList(t, outsideTorrents(1, 0)).URL)
			feedStore(t, x.dl)
			var id, dl int64
			_ = x.s.Read().QueryRow("SELECT id, downloader_id FROM downloads").Scan(&id, &dl)
			m := x.dl.Manager()
			if err := m.Remove(ctx, id, RemoveChoice{InClient: InClientLeave}, luis, "luis"); err != nil {
				t.Fatal(err)
			}
			want := 1
			switch how {
			case "not added":
				want = 0
			case "in HolyArrs":
				if err := m.ShowItems(ctx, dl, []string{strings.ToUpper(one)}); err != nil {
					t.Fatal(err)
				}
			case "in the client":
				exec41(t, x.s, "UPDATE dl_items SET hidden_at = NULL") // as the reader's write does
				later := strings.Replace(outsideTorrents(1, 0), "1700000000", fmt.Sprint(time.Now().Add(time.Minute).Unix()), 1)
				pointQB(t, x, qbList(t, later).URL)
				feedStore(t, x.dl)
			}
			if v := view(t, x.srv.URL+"/api/v1/downloads/view"); v.OutsideTotal != want {
				t.Fatalf("outside %d, want %d", v.OutsideTotal, want)
			}
		})
	}
}
