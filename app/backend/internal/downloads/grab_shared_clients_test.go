package downloads

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// secondClient adds another qBittorrent of its own next to the first one.
func secondClient(t *testing.T, w *world, priority int) (*fakeQbit, int64) {
	t.Helper()
	f, u := startFake(t)
	return f, w.addDownloader(t, &domain.Downloader{Name: "Second qBittorrent", Adapter: "qbittorrent", Protocol: "torrent", URL: u, Priority: priority, AllowLocal: true})
}

// foreignTorrent is a Downloader that already has the torrent for another app.
type foreignTorrent struct{ attemptEngine }

func (*foreignTorrent) Get(context.Context, string) (Job, error) {
	return Job{ID: hash, Category: "sonarr"}, nil
}

// The torrent one episode downloads in one Downloader is not added to another
// Downloader for the next episode, whichever of them the send tries first.
func TestSharedTorrentIsNotAddedToAnotherDownloader(t *testing.T) {
	for name, priority := range map[string]int{"next by priority": 2, "in turn": 1} {
		t.Run(name, func(t *testing.T) {
			w, m, second, secondRel := sharedPack(t)
			other, _ := secondClient(t, w, priority)
			ctx := context.Background()
			if _, err := m.Grab(ctx, w.slotID, w.relID, domain.System); err != nil {
				t.Fatal(err)
			}
			if err := m.HandleGrab(ctx, grabOf(second, secondRel, 1)); err != nil {
				t.Fatalf("the Job should end, not retry: %v", err)
			}
			if a, b := len(w.fake.added), len(other.added); a != 1 || b != 0 {
				t.Fatalf("%d adds to the first Downloader and %d to the other", a, b)
			}
			wantFellBack(t, w, second, secondRel)
		})
	}
	t.Run("hash only in the file", func(t *testing.T) {
		file := []byte("d4:infod6:lengthi5e4:name5:a.mkv12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee")
		h, err := torrentFileHash(file)
		if err != nil {
			t.Fatal(err)
		}
		reads := 0
		src := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { reads++; _, _ = rw.Write(file) }))
		t.Cleanup(src.Close)
		w, m, second, secondRel := sharedPack(t)
		other, _ := secondClient(t, w, 2)
		w.exec(t, "UPDATE slots SET state = 'downloading' WHERE id = ?", w.slotID)
		w.exec(t, "UPDATE downloads SET slot_ids = ? WHERE id = ?", jsonIDs([]int64{w.slotID}), w.oldRow(t, 1, h, "downloading"))
		w.exec(t, "UPDATE releases SET info_hash = NULL, link_ref = ?", src.URL+"/e2.torrent")
		w.exec(t, "UPDATE sources SET url = ?", src.URL+"/api")
		if err := m.HandleGrab(context.Background(), grabOf(second, secondRel, 1)); err != nil {
			t.Fatalf("the Job should end, not retry: %v", err)
		}
		if n := len(w.fake.added) + len(other.added); n != 0 || reads != 1 {
			t.Fatalf("%d adds, the file was read %d times", n, reads)
		}
		wantFellBack(t, w, second, secondRel)
	})
}

// hashless makes every listing one without an info hash, where the hash is only in
// its torrent file, and gives that hash.
func hashless(t *testing.T, w *world) string {
	t.Helper()
	file := []byte("d4:infod6:lengthi5e4:name5:a.mkv12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee")
	h, err := torrentFileHash(file)
	if err != nil {
		t.Fatal(err)
	}
	src := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write(file) }))
	t.Cleanup(src.Close)
	w.exec(t, "UPDATE releases SET info_hash = NULL, link_ref = ?", src.URL+"/e.torrent")
	w.exec(t, "UPDATE sources SET url = ?", src.URL+"/api")
	return h
}

// Two episodes sent at the same moment to two Downloaders: while the first is
// being added, the second one waits without using up a try, and once the first
// has its Download the second looks for another Release.
func TestSharedTorrentSentToTwoDownloadersAtOnce(t *testing.T) {
	for _, tc := range []struct {
		name, adapter      string
		inFile, onlyOneTry bool
	}{
		{"hash known", "qbittorrent", false, false},
		{"hash known, next Downloader off", "qbittorrent", false, true},
		{"hash only in the file", "qbittorrent", true, false},
		{"hash only in the file, Transmission", "transmission", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, m, second, secondRel := sharedPack(t)
			_, otherID := secondClient(t, w, 1)
			torrent := hash
			if tc.inFile {
				torrent = hashless(t, w)
			}
			// Sends to one host wait for each other, so the second one gets its own.
			w.exec(t, "UPDATE downloaders SET adapter = ?", tc.adapter)
			w.exec(t, "UPDATE downloaders SET url = 'http://second-lab' WHERE id = ?", otherID)
			if tc.onlyOneTry {
				w.exec(t, "INSERT OR REPLACE INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('what_to_pick', 'try_next_downloader', 'false', '', '{}', '', '{}')")
			}
			ctx := context.Background()
			var early error
			one := &attemptEngine{}
			one.add = func(AddRequest) (string, error) {
				short, stop := context.WithTimeout(ctx, 3*time.Second)
				defer stop()
				early = m.HandleGrab(short, grabOf(second, secondRel, 1))
				return torrent, nil
			}
			two := &attemptEngine{add: func(AddRequest) (string, error) { return torrent, nil }}
			m.Engine = func(d domain.Downloader) (Engine, error) {
				if d.ID == otherID {
					return two, nil
				}
				return one, nil
			}
			if err := m.HandleGrab(ctx, grabOf(w.slotID, w.relID, 1)); err != nil {
				t.Fatal(err)
			}
			if len(one.requests) != 1 || len(two.requests) != 0 || w.countDownloads(t) != 1 {
				t.Fatalf("%d and %d adds, %d Downloads", len(one.requests), len(two.requests), w.countDownloads(t))
			}
			if st := slotByID(t, w, second).State; early != nil || st != mediafiles.SlotChosen {
				t.Fatalf("the second episode is %s after %v, want it to wait without a failed try", st, early)
			}
			if err := m.HandleGrab(ctx, grabOf(second, secondRel, 1)); err != nil {
				t.Fatalf("the Job should end, not retry: %v", err)
			}
			wantFellBack(t, w, second, secondRel)
		})
	}
}

// Of two sends without a known hash the one that reads its file first goes on,
// also when it began later. The other one is refused, so never both and never
// none of them.
func TestSharedTorrentLaterSendCanBeFirst(t *testing.T) {
	w, m, second, secondRel := sharedPack(t)
	_, otherID := secondClient(t, w, 1)
	torrent := hashless(t, w)
	w.exec(t, "UPDATE downloaders SET url = 'http://second-lab' WHERE id = ?", otherID)
	e := &attemptEngine{add: func(AddRequest) (string, error) { return torrent, nil }}
	m.Engine = func(domain.Downloader) (Engine, error) { return e, nil }
	ctx := context.Background()
	nested := false
	m.Link = func(_ context.Context, rel domain.Release) (string, error) {
		if !nested {
			nested = true
			if err := m.HandleGrab(ctx, grabOf(second, secondRel, 1)); err != nil {
				t.Errorf("the later send: %v", err)
			}
		}
		return rel.LinkRef, nil
	}
	if err := m.HandleGrab(ctx, grabOf(w.slotID, w.relID, 1)); err != nil {
		t.Fatal(err)
	}
	if n := len(e.requests); n != 1 || slotByID(t, w, second).State != mediafiles.SlotDownloading {
		t.Fatalf("%d adds, the later episode is %s", n, slotByID(t, w, second).State)
	}
	wantFellBack(t, w, w.slotID, w.relID)
}

// A Downloader that stays silent after taking a send holds only that episode:
// the next ones use the other Downloader.
func TestSharedTorrentSilentDownloaderHoldsNoOtherEpisode(t *testing.T) {
	for name, inFile := range map[string]bool{"hash known": false, "hash only in the file": true} {
		t.Run(name, func(t *testing.T) {
			w, m, second, secondRel := sharedPack(t)
			_, otherID := secondClient(t, w, 1)
			torrent := hash
			if inFile {
				torrent = hashless(t, w)
			}
			silent := &attemptEngine{add: func(AddRequest) (string, error) { return "", errors.Join(ErrUncertain, errDownloaderUnavailable) }}
			healthy := &attemptEngine{add: func(AddRequest) (string, error) { return torrent, nil }}
			m.Engine = func(d domain.Downloader) (Engine, error) {
				if d.ID == otherID {
					return healthy, nil
				}
				return silent, nil
			}
			ctx := context.Background()
			if err := m.HandleGrab(ctx, grabOf(w.slotID, w.relID, 1)); !errors.Is(err, ErrUncertain) {
				t.Fatalf("got %v, want an unknown outcome", err)
			}
			if err := m.HandleGrab(ctx, grabOf(second, secondRel, 1)); err != nil {
				t.Fatalf("the healthy Downloader was not used: %v", err)
			}
			if st := slotByID(t, w, second).State; st != mediafiles.SlotDownloading || len(healthy.requests) != 1 {
				t.Fatalf("the second episode is %s after %d adds", st, len(healthy.requests))
			}
			if w.openSends(t) != 1 || w.slot(t).State != mediafiles.SlotChosen {
				t.Fatal("the send without an answer was not kept")
			}
		})
	}
}

// A listing that is a magnet and names no info hash is known by the magnet's own,
// whichever Downloader is asked.
func TestSharedTorrentMagnetWithoutAStoredHash(t *testing.T) {
	for _, adapter := range []string{"qbittorrent", "transmission", "deluge", "rtorrent", "aria2"} {
		t.Run(adapter, func(t *testing.T) {
			w, m, second, secondRel := sharedPack(t)
			_, otherID := secondClient(t, w, 0)
			w.exec(t, "UPDATE downloaders SET adapter = ? WHERE id = ?", adapter, otherID)
			w.exec(t, "UPDATE releases SET info_hash = NULL, link_ref = ? WHERE id = ?", "magnet:?xt=urn:btih:"+hash, secondRel)
			w.exec(t, "UPDATE slots SET state = 'downloading' WHERE id = ?", w.slotID)
			w.exec(t, "UPDATE downloads SET slot_ids = ? WHERE id = ?", jsonIDs([]int64{w.slotID}), w.oldRow(t, 1, hash, "downloading"))
			e := &attemptEngine{add: func(r AddRequest) (string, error) {
				if r.Skip[hash] {
					return "", torrentTaken{hash}
				}
				return hash, nil
			}}
			m.Engine = func(domain.Downloader) (Engine, error) { return e, nil }
			if err := m.HandleGrab(context.Background(), grabOf(second, secondRel, 1)); err != nil {
				t.Fatalf("the Job should end, not retry: %v", err)
			}
			wantFellBack(t, w, second, secondRel)
		})
	}
}

// A send that panics holds the torrent for no one.
func TestSharedTorrentPanicEndsTheSend(t *testing.T) {
	w, m, second, secondRel := sharedPack(t)
	_, otherID := secondClient(t, w, 1)
	w.exec(t, "UPDATE downloaders SET url = 'http://second-lab' WHERE id = ?", otherID)
	healthy := &attemptEngine{add: func(AddRequest) (string, error) { return hash, nil }}
	m.Engine = func(d domain.Downloader) (Engine, error) {
		if d.ID == otherID {
			return healthy, nil
		}
		return &attemptEngine{add: func(AddRequest) (string, error) { panic("broken adapter") }}, nil
	}
	ctx := context.Background()
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("the send did not panic")
			}
		}()
		_ = m.HandleGrab(ctx, grabOf(w.slotID, w.relID, 1))
	}()
	if err := m.HandleGrab(ctx, grabOf(second, secondRel, 1)); err != nil {
		t.Fatal(err)
	}
	if st := slotByID(t, w, second).State; st != mediafiles.SlotDownloading {
		t.Fatalf("the second episode is %s", st)
	}
}

// markLive notes whether the send still held its torrent when the Slot's new
// state, written with the Download, is told.
type markLive struct {
	*world
	m    *Manager
	held []bool
}

func (l *markLive) Publish(topic string, data any) uint64 {
	if topic == "slot" {
		l.m.mu.Lock()
		l.held = append(l.held, len(l.m.sending) == 1)
		l.m.mu.Unlock()
	}
	return l.world.Publish(topic, data)
}

// The torrent is held until the Download is written, and not after the send.
func TestSharedTorrentHeldUntilTheDownloadIsWritten(t *testing.T) {
	w, m, _, _ := sharedPack(t)
	live := &markLive{world: w, m: m}
	m.Live = live
	if _, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System); err != nil {
		t.Fatal(err)
	}
	if len(live.held) != 1 || !live.held[0] || len(m.sending) != 0 {
		t.Fatalf("held %v when the Download was written, %d left after", live.held, len(m.sending))
	}
}

// Waiting for another episode's send is no failed try, but not for ever: a Job
// that is old by then tries and ends as usual.
func TestSharedTorrentWaitHasALimit(t *testing.T) {
	w, m, second, secondRel := sharedPack(t)
	ctx := context.Background()
	if !m.beginSending(999, w.slotID, nil, hash) {
		t.Fatal("could not hold the torrent")
	}
	if err := m.HandleGrab(ctx, grabOf(second, secondRel, 1)); err != nil {
		t.Fatalf("a new Job should wait: %v", err)
	}
	old := grabOf(second, secondRel, 5)
	old.Job.CreatedAt = time.Now().Add(-notArrivedGrace - time.Minute)
	if err := m.HandleGrab(ctx, old); !errors.Is(err, errSending) {
		t.Fatalf("got %v, want the wait to count as a try", err)
	}
	if st := slotByID(t, w, second).State; st != mediafiles.SlotWanted {
		t.Fatalf("after the last try the episode is %s", st)
	}
}

// The check of old sends leaves an episode alone whose torrent is being sent for
// another one.
func TestSharedTorrentSettleLeavesAWaitingEpisode(t *testing.T) {
	w, m, second, secondRel := sharedPack(t)
	ctx := context.Background()
	_, otherID := secondClient(t, w, 2)
	if _, err := m.claimAttempt(ctx, w.downloader(t, otherID), secondRel, second); err != nil {
		t.Fatal(err)
	}
	// Its Downloader was removed, so the send starts afresh with the other one.
	w.exec(t, "UPDATE downloaders SET removed = 1 WHERE id = ?", otherID)
	w.advance(notArrivedGrace + time.Minute)
	if !m.beginSending(999, w.slotID, nil, hash) {
		t.Fatal("could not hold the torrent")
	}
	m.settleAttempts(ctx)
	if sl := slotByID(t, w, second); sl.State != mediafiles.SlotChosen {
		t.Fatalf("the episode is %s with the reason %v", sl.State, sl.LastReason)
	}
}

// The next Downloader is still asked when the torrent is not another episode's:
// it is another app's, or the copy of another Version. Movies are as before.
func TestSharedTorrentStillTriesTheNextDownloader(t *testing.T) {
	t.Run("another app's torrent", func(t *testing.T) {
		w, m, second, secondRel := sharedPack(t)
		_, otherID := secondClient(t, w, 2)
		w.exec(t, "UPDATE downloaders SET adapter = 'transmission' WHERE id = 1")
		theirs, ours := &foreignTorrent{}, &attemptEngine{add: func(AddRequest) (string, error) { return hash, nil }}
		m.Engine = func(d domain.Downloader) (Engine, error) {
			if d.ID == otherID {
				return ours, nil
			}
			return theirs, nil
		}
		if err := m.HandleGrab(context.Background(), grabOf(second, secondRel, 1)); err != nil {
			t.Fatal(err)
		}
		if len(theirs.requests) != 0 || len(ours.requests) != 1 || slotByID(t, w, second).State != mediafiles.SlotDownloading {
			t.Fatalf("%d and %d adds, slot %s", len(theirs.requests), len(ours.requests), slotByID(t, w, second).State)
		}
	})
	t.Run("another Version", func(t *testing.T) {
		w, m, _, secondRel := sharedPack(t)
		other, _ := secondClient(t, w, 2)
		ctx := context.Background()
		first, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		w.followingSlot(t, mediafiles.SlotChosen, first)
		var copied int64
		if err := w.s.Read().QueryRow("SELECT max(id) FROM slots").Scan(&copied); err != nil {
			t.Fatal(err)
		}
		w.exec(t, "UPDATE slots SET active_download_id = NULL, chosen_release_id = ? WHERE id = ?", secondRel, copied)
		if err := m.HandleGrab(ctx, grabOf(copied, secondRel, 1)); err != nil {
			t.Fatal(err)
		}
		if len(other.added) != 1 || slotByID(t, w, copied).State != mediafiles.SlotDownloading {
			t.Fatalf("%d adds, slot %s", len(other.added), slotByID(t, w, copied).State)
		}
	})
	t.Run("a movie", func(t *testing.T) {
		w, m, second, secondRel := sharedPack(t)
		w.exec(t, "UPDATE titles SET kind = 'movie'")
		other, _ := secondClient(t, w, 2)
		ctx := context.Background()
		if _, err := m.Grab(ctx, w.slotID, w.relID, domain.System); err != nil {
			t.Fatal(err)
		}
		if err := m.HandleGrab(ctx, grabOf(second, secondRel, 1)); err != nil || len(other.added) != 1 {
			t.Fatalf("%d adds: %v", len(other.added), err)
		}
	})
}

// openSends counts the sends whose outcome is still unknown.
func (w *world) openSends(t *testing.T) (n int) {
	t.Helper()
	if err := w.s.Read().QueryRow("SELECT count(*) FROM downloader_attempts WHERE state = 'pending'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A stop right after the clash with another episode's Download was found leaves
// no send open: the clash and the end of the send are one write.
func TestSharedTorrentClashClosesTheSendAtOnce(t *testing.T) {
	w, m, second, secondRel := sharedPack(t)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	added, looks := false, 0
	m.Engine = func(domain.Downloader) (Engine, error) {
		return &attemptEngine{add: func(AddRequest) (string, error) {
			w.oldRow(t, 1, hash, "downloading")
			added = true
			return hash, nil
		}}, nil
	}
	// After the add, the clock is read for the send spacing and in the write that
	// finds the clash. Any later write comes after the stop.
	m.Now = func() time.Time {
		if added {
			if looks++; looks == 3 {
				stop()
			}
		}
		return w.now()
	}
	if _, err := m.Grab(ctx, second, secondRel, domain.System); err == nil {
		t.Fatal("took the other episode's torrent")
	}
	if n := w.openSends(t); looks < 2 || n != 0 {
		t.Fatalf("%d sends left open after %d looks at the clock", n, looks)
	}
}

// uncertainClash sends the second episode's Release without a clear answer while
// the first episode's Download of the same torrent is written.
func uncertainClash(t *testing.T) (w *world, m *Manager, second, secondRel int64) {
	t.Helper()
	w, m, second, secondRel = sharedPack(t)
	e := &attemptEngine{add: func(r AddRequest) (string, error) {
		if !r.ReconcileOnly {
			w.oldRow(t, 1, hash, "downloading")
		}
		return "", errors.Join(ErrUncertain, errors.New("no answer"))
	}}
	m.Engine = func(domain.Downloader) (Engine, error) { return e, nil }
	if err := m.HandleGrab(context.Background(), grabOf(second, secondRel, 1)); !errors.Is(err, ErrUncertain) {
		t.Fatalf("got %v, want an unknown outcome", err)
	}
	if w.openSends(t) != 1 || slotByID(t, w, second).State != mediafiles.SlotChosen {
		t.Fatal("the send with an unknown outcome was not kept")
	}
	return w, m, second, secondRel
}

// A send without a clear answer whose torrent turns out to be the other
// episode's ends on the next try, not when that Download is over.
func TestSharedTorrentUnknownSendEndsOnTheNextTry(t *testing.T) {
	w, m, second, secondRel := uncertainClash(t)
	if err := m.HandleGrab(context.Background(), grabOf(second, secondRel, 2)); err != nil {
		t.Fatalf("the Job should end, not retry: %v", err)
	}
	wantFellBack(t, w, second, secondRel)
}

// The check of old sends does the same once the Job has used all its tries.
func TestSharedTorrentUnknownSendSettledLaterSearchesAgain(t *testing.T) {
	w, m, second, secondRel := uncertainClash(t)
	w.advance(notArrivedGrace + time.Minute)
	m.settleAttempts(context.Background())
	wantFellBack(t, w, second, secondRel)
}

// A send without a clear answer that did reach its own Downloader is kept and
// found again, even when another Downloader has the torrent for another episode.
func TestSharedTorrentKeepsASendThatWentThrough(t *testing.T) {
	w, m, second, secondRel := sharedPack(t)
	_, otherID := secondClient(t, w, 2)
	e := &attemptEngine{add: func(r AddRequest) (string, error) {
		if r.ReconcileOnly {
			return hash, nil
		}
		w.exec(t, "UPDATE downloads SET slot_ids = ? WHERE id = ?", jsonIDs([]int64{w.slotID}), w.oldRow(t, otherID, hash, "downloading"))
		return "", errors.Join(ErrUncertain, errors.New("no answer"))
	}}
	m.Engine = func(domain.Downloader) (Engine, error) { return &noJobInfo{e}, nil }
	ctx := context.Background()
	if err := m.HandleGrab(ctx, grabOf(second, secondRel, 1)); !errors.Is(err, ErrUncertain) {
		t.Fatalf("got %v, want an unknown outcome", err)
	}
	if err := m.HandleGrab(ctx, grabOf(second, secondRel, 2)); err != nil {
		t.Fatal(err)
	}
	if sl := slotByID(t, w, second); sl.State != mediafiles.SlotDownloading || w.openSends(t) != 0 || len(w.searched()) != 0 {
		t.Fatalf("slot %s, %d open sends, searched %v", sl.State, w.openSends(t), w.searched())
	}
}

// noJobInfo finds a job by its hash once a send was made.
type noJobInfo struct{ *attemptEngine }

func (e *noJobInfo) Get(context.Context, string) (Job, error) {
	if len(e.requests) == 0 {
		return Job{}, ErrNotFound
	}
	return Job{ID: hash, Category: "holyarrs", State: StateDownloading}, nil
}

// A Release picked by hand for one episode is not hand-picked for another one
// that a search chose it for.
func TestSharedTorrentPickedByHandForAnotherEpisode(t *testing.T) {
	w, m, second, secondRel := sharedPack(t)
	ctx := context.Background()
	if _, err := m.Grab(ctx, w.slotID, w.relID, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := w.s.AddEvent(ctx, &domain.Event{Actor: domain.System, Kind: "release_chosen_by_hand", Summary: "Chosen by hand", SlotID: &w.slotID,
		Data: map[string]any{"release_id": secondRel}, At: w.now()}); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleGrab(ctx, grabOf(second, secondRel, 1)); err != nil {
		t.Fatal(err)
	}
	wantFellBack(t, w, second, secondRel)
	if r := slotByID(t, w, second).LastReason; r == nil || !strings.HasPrefix(*r, "not sent: ") {
		t.Fatalf("reason %v", r)
	}
}
