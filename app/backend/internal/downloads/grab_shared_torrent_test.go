package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// sharedPack is two episodes of one show, each chosen for a listing of its own,
// where both listings are the same torrent.
func sharedPack(t *testing.T) (w *world, m *Manager, second, secondRel int64) {
	t.Helper()
	// These tests are about a torrent whose files are not listed in time: with a
	// list, the other episode joins the download (TestJoinShared).
	was := fileListGrace
	fileListGrace = -100 * 365 * 24 * time.Hour // over at once, whatever the test clock says
	t.Cleanup(func() { fileListGrace = was })
	w, m = setup(t)
	w.exec(t, "UPDATE titles SET kind = 'show'")
	secondRel = otherRelease(t, w)
	w.exec(t, "UPDATE releases SET info_hash = ? WHERE id = ?", hash, secondRel)
	second = addSibling(t, w, secondRel)
	w.exec(t, "UPDATE items SET kind = 'episode'")
	return w, m, second, secondRel
}

// grabOf is the grab Job of one Slot on its nth try.
func grabOf(slotID, relID int64, attempt int) *jobs.Run {
	return &jobs.Run{Job: domain.Job{Meta: database.Meta{CreatedAt: time.Now()}, Subject: &domain.Subject{Type: "slot", ID: slotID}, Params: map[string]any{"release_id": float64(relID)}, Attempt: attempt, MaxAttempts: 5}}
}

func (w *world) searched() []int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.failedSlots)
}

// wantFellBack checks that the second episode is wanted with the reason, is
// searched again once, and keeps its Release usable for later.
func wantFellBack(t *testing.T, w *world, second, secondRel int64) {
	t.Helper()
	sl := slotByID(t, w, second)
	if sl.State != mediafiles.SlotWanted || sl.ChosenReleaseID != nil || sl.LastReason == nil || !strings.Contains(*sl.LastReason, "belongs to another download") {
		t.Fatalf("the second episode is %s with the reason %v", sl.State, sl.LastReason)
	}
	if got := w.searched(); !slices.Equal(got, []int64{second}) {
		t.Fatalf("searched again %v, want only the second episode once", got)
	}
	var rel domain.Release
	if err := database.Get(context.Background(), w.s.Read(), "releases", secondRel, &rel); err != nil || rel.State != "passed_over" {
		t.Fatalf("its Release is %s (%v), want passed over and not turned down", rel.State, err)
	}
	if n := w.countDownloads(t); n != 1 {
		t.Fatalf("%d Downloads", n)
	}
	var open int
	if err := w.s.Read().QueryRow("SELECT count(*) FROM downloader_attempts WHERE state = 'pending'").Scan(&open); err != nil || open != 0 {
		t.Fatalf("%d sends left open (%v)", open, err)
	}
}

// While one episode downloads the torrent, another episode chosen for it cannot
// have it. Trying again changes nothing, so it looks for another Release at once.
func TestSharedTorrentRunningFallsBack(t *testing.T) {
	w, m, second, secondRel := sharedPack(t)
	ctx := context.Background()
	first, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.HandleGrab(ctx, grabOf(second, secondRel, 1)); err != nil {
		t.Fatalf("the Job should end, not retry: %v", err)
	}
	wantFellBack(t, w, second, secondRel)
	if d := w.download(t, first); !slices.Equal(d.SlotIDs, []int64{w.slotID}) || w.slot(t).State != mediafiles.SlotDownloading {
		t.Fatalf("the first episode's download changed: %+v", d)
	}
}

// Every torrent Downloader refuses it the same way, also when the hash is only
// known once the torrent file is read. That hash is kept, so the next search
// knows the listing.
func TestSharedTorrentHashLearnedFromTheFile(t *testing.T) {
	file := []byte("d4:infod6:lengthi5e4:name5:a.mkv12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee")
	h, err := torrentFileHash(file)
	if err != nil {
		t.Fatal(err)
	}
	src := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write(file) }))
	t.Cleanup(src.Close)
	check := func(t *testing.T, w *world, m *Manager, downloader int64, adds func() int) {
		w.exec(t, "UPDATE titles SET kind = 'show'")
		w.exec(t, "UPDATE releases SET info_hash = NULL, link_ref = ?", src.URL+"/e2.torrent")
		w.exec(t, "UPDATE sources SET url = ?", src.URL+"/api")
		w.oldRow(t, downloader, h, "downloading")
		if err := m.HandleGrab(context.Background(), grabOf(w.slotID, w.relID, 1)); err != nil {
			t.Fatalf("the Job should end, not retry: %v", err)
		}
		if n := adds(); n != 0 {
			t.Fatalf("%d adds", n)
		}
		wantFellBack(t, w, w.slotID, w.relID)
		if got := w.release(t).InfoHash; got == nil || *got != h {
			t.Fatalf("the learned hash was not kept: %v", got)
		}
	}
	for _, e := range resendEngines {
		t.Run(e.name, func(t *testing.T) {
			w, m, c, did := resendRig(t, e.harness)
			check(t, w, m, did, c.adds)
		})
	}
	t.Run("qbittorrent", func(t *testing.T) {
		w, m := setup(t)
		check(t, w, m, 1, func() int { return len(w.fake.added) })
	})
}

// Once the first episode is imported or its download failed, the torrent is free:
// the next episode takes it from the Downloader without a second add.
func TestSharedTorrentOverIsTakenByTheNextEpisode(t *testing.T) {
	for _, tc := range []struct{ name, download, slot string }{
		{"imported", "finished", "in_library"},
		{"failed", "failed", "wanted"},
		{"removed", "cleaned", "wanted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, m, second, secondRel := sharedPack(t)
			ctx := context.Background()
			first, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			w.fake.set(hash, map[string]any{"name": "Show.S01", "state": "uploading", "progress": 1.0, "category": "holyarrs", "save_path": "/data/downloads/complete"})
			w.exec(t, "UPDATE downloads SET state = ? WHERE id = ?", tc.download, first)
			w.exec(t, "UPDATE slots SET state = ?, chosen_release_id = NULL WHERE id = ?", tc.slot, w.slotID)
			if err := m.HandleGrab(ctx, grabOf(second, secondRel, 1)); err != nil {
				t.Fatal(err)
			}
			if sl := slotByID(t, w, second); sl.State != mediafiles.SlotDownloading || sl.ActiveDownloadID == nil || *sl.ActiveDownloadID != first {
				t.Fatalf("the second episode is %s on %v", sl.State, sl.ActiveDownloadID)
			}
			if n := len(w.fake.added); n != 1 || len(w.searched()) != 0 {
				t.Fatalf("%d adds, searched %v", n, w.searched())
			}
			if st := w.slot(t).State; st != mediafiles.SlotState(tc.slot) {
				t.Fatalf("the first episode is now %s", st)
			}
			mustSync(t, ctx, m)
			if d := w.download(t, first); d.State != "finished" || !slices.Equal(d.SlotIDs, []int64{second}) || !slices.Contains(w.finshed, first) {
				t.Fatalf("download %s for %v, finished %v", d.State, d.SlotIDs, w.finshed)
			}
		})
	}
}

// Two episodes sent at the same moment both pass the first look. One gets the
// torrent, the other looks for another Release and leaves no send open.
func TestSharedTorrentGrabbedAtTheSameMoment(t *testing.T) {
	t.Run("the other's row comes in between", func(t *testing.T) {
		w, m, second, secondRel := sharedPack(t)
		w.exec(t, "UPDATE slots SET state = 'wanted', chosen_release_id = NULL WHERE id = ?", w.slotID)
		m.Link = func(_ context.Context, rel domain.Release) (string, error) {
			w.oldRow(t, 1, hash, "downloading")
			return rel.LinkRef, nil
		}
		if err := m.HandleGrab(context.Background(), grabOf(second, secondRel, 1)); err != nil {
			t.Fatalf("the Job should end, not retry: %v", err)
		}
		wantFellBack(t, w, second, secondRel)
	})
	t.Run("two Jobs", func(t *testing.T) {
		w, m, second, secondRel := sharedPack(t)
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, r := range []*jobs.Run{grabOf(w.slotID, w.relID, 1), grabOf(second, secondRel, 1)} {
			wg.Add(1)
			go func() { defer wg.Done(); errs[i] = m.HandleGrab(context.Background(), r) }()
		}
		wg.Wait()
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("a Job retries: %v", errs)
		}
		a, b := w.slot(t).State, slotByID(t, w, second).State
		if a == mediafiles.SlotDownloading {
			wantFellBack(t, w, second, secondRel)
		} else if b == mediafiles.SlotDownloading {
			wantFellBack(t, w, w.slotID, w.relID)
		} else {
			t.Fatalf("episodes %s and %s, want one downloading", a, b)
		}
	})
}

// A Release a person picked is not swapped for another one: the episode goes back
// to wanted with the reason.
func TestSharedTorrentPickedByHandIsNotReplaced(t *testing.T) {
	w, m, second, secondRel := sharedPack(t)
	ctx := context.Background()
	if _, err := m.Grab(ctx, w.slotID, w.relID, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := w.s.AddEvent(ctx, &domain.Event{Actor: domain.System, Kind: "release_chosen_by_hand", Summary: "Chosen by hand", SlotID: &second,
		Data: map[string]any{"release_id": secondRel}, At: w.now()}); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleGrab(ctx, grabOf(second, secondRel, 1)); err != nil {
		t.Fatalf("the Job should end, not retry: %v", err)
	}
	if sl := slotByID(t, w, second); sl.State != mediafiles.SlotWanted || sl.LastReason == nil || !strings.Contains(*sl.LastReason, "belongs to another download") {
		t.Fatalf("the episode is %s with the reason %v", sl.State, sl.LastReason)
	}
	if got := w.searched(); len(got) != 0 {
		t.Fatalf("searched again: %v", got)
	}
}

// A torrent of another app is refused as before: never touched, tried again by
// the Job, and no search of its own.
func TestSharedTorrentOfAnotherAppStaysRefused(t *testing.T) {
	for _, e := range resendEngines {
		t.Run(e.name, func(t *testing.T) {
			t.Parallel()
			w, m, c, _ := resendRig(t, e.harness)
			w.exec(t, "UPDATE titles SET kind = 'show'")
			theirs := c.release
			theirs.Category = "sonarr"
			if _, err := c.engine.Add(context.Background(), theirs); err != nil {
				t.Fatal(err)
			}
			if err := m.HandleGrab(context.Background(), grabOf(w.slotID, w.relID, 1)); err == nil {
				t.Fatal("took a torrent in another category")
			}
			if n := c.adds(); n != 1 || w.countDownloads(t) != 0 || len(w.searched()) != 0 || w.slot(t).State != mediafiles.SlotChosen {
				t.Fatalf("%d adds, %d Downloads, searched %v, slot %s", n, w.countDownloads(t), w.searched(), w.slot(t).State)
			}
		})
	}
}

// sameJobID is a Usenet Downloader that answers every send with one job id.
type sameJobID struct {
	Engine
	adds int
}

func (e *sameJobID) Add(context.Context, AddRequest) (string, error) { e.adds++; return "job1", nil }

// A Usenet job id that is still in use is an odd answer, not a shared torrent:
// the Job tries again as before.
func TestSharedTorrentLeavesUsenetAlone(t *testing.T) {
	w, m := setup(t)
	w.exec(t, "UPDATE titles SET kind = 'show'")
	w.exec(t, "UPDATE releases SET protocol = 'usenet', info_hash = NULL, link_ref = 'http://fake-indexer/e2.nzb'")
	did := w.addDownloader(t, &domain.Downloader{Name: "Lab SABnzbd", Adapter: "sabnzbd", Protocol: "usenet", URL: "http://lab-sab", Category: "tv", Priority: 1, AllowLocal: true})
	e := &sameJobID{}
	m.Engine = func(domain.Downloader) (Engine, error) { return e, nil }
	w.oldRow(t, did, "job1", "downloading")
	err := m.HandleGrab(context.Background(), grabOf(w.slotID, w.relID, 1))
	if err == nil || !strings.Contains(err.Error(), "still in use") {
		t.Fatalf("got %v, want the Job to try again", err)
	}
	if e.adds != 1 || w.slot(t).State != mediafiles.SlotChosen || len(w.searched()) != 0 {
		t.Fatalf("%d adds, slot %s, searched %v", e.adds, w.slot(t).State, w.searched())
	}
}

// Movies and albums keep the retries they had.
func TestSharedTorrentOfAMovieOrAlbumIsUnchanged(t *testing.T) {
	for _, kind := range []string{"movie", "artist"} {
		t.Run(kind, func(t *testing.T) {
			w, m := setup(t)
			w.exec(t, "UPDATE titles SET kind = ?", kind)
			w.oldRow(t, 1, hash, "downloading")
			for try := 1; try <= 5; try++ {
				if st := w.slot(t).State; st != mediafiles.SlotChosen {
					t.Fatalf("before try %d the Slot is %s", try, st)
				}
				if err := m.HandleGrab(context.Background(), grabOf(w.slotID, w.relID, try)); err == nil {
					t.Fatalf("try %d ended the Job", try)
				}
			}
			if st := w.slot(t).State; st != mediafiles.SlotWanted || len(w.searched()) != 0 {
				t.Fatalf("slot %s, searched %v", st, w.searched())
			}
		})
	}
}
