package downloads

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// sentOnly grabs a Release qBittorrent answers yes to and never lists, as it
// does when it cannot fetch the link it was given.
func sentOnly(t *testing.T, w *world, m *Manager) int64 {
	t.Helper()
	id, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// readerRow records a torrent as the background reader does: seen, then gone.
func (w *world) readerRow(t *testing.T, key, altID string, at time.Time) {
	t.Helper()
	when := database.FormatTime(at)
	w.exec(t, "INSERT INTO dl_items (downloader_id, key, last_change_at, gone_at, data) VALUES (1, ?, ?, ?, json_object('AltID', ?))", key, when, when, altID)
}

// wantReason checks how a download that ended while missing reads.
func wantReason(t *testing.T, w *world, id int64, want string) {
	t.Helper()
	d := w.download(t, id)
	if d.State != "vanished" || d.StateReason == nil {
		t.Fatalf("download %s %v", d.State, d.StateReason)
	}
	if !strings.HasPrefix(*d.StateReason, want) {
		t.Fatalf("reason %q, want %q", *d.StateReason, want)
	}
}

const (
	readsUnseen  = "never seen in Lab qBittorrent after it was sent"
	readsRemoved = "removed outside HolyArrs"
)

// Nobody is known to have removed a torrent that never showed up, so neither the
// download, its History line nor the turned-down Release may say so. What
// happens next is the same as for a removed one: the Release is replaced.
func TestTorrentNeverSeenIsNotCalledRemoved(t *testing.T) {
	w, m := setup(t)
	id := sentOnly(t, w, m)
	missAll(w, m, missedSyncs+1)
	wantReason(t, w, id, readsUnseen)
	r := w.release(t)
	down, _ := r.Verdict["turned_down_reason"].(string)
	for where, s := range map[string]string{"history": summaryOf(t, w, "download_vanished", id), "release": down} {
		if strings.Contains(strings.ToLower(s), readsRemoved) || !strings.Contains(strings.ToLower(s), strings.ToLower(readsUnseen)) {
			t.Errorf("%s says %q", where, s)
		}
	}
	if r.State != "turned_down" || w.slot(t).State != mediafiles.SlotFailed || len(w.failedSlots) != 1 {
		t.Fatalf("release %s slot %s searched %v", r.State, w.slot(t).State, w.failedSlots)
	}
}

// The reader's record says whether a torrent was there between two syncs. A
// record from before the send is from an earlier try.
func TestReaderRecordTellsSeenFromUnseen(t *testing.T) {
	for _, tc := range []struct {
		name, key, altID string
		after            time.Duration
		want             string
	}{
		{"seen after the send", hash, "", time.Minute, readsRemoved},
		{"hybrid torrent seen by its second hash", "v2" + hash, hash, time.Minute, readsRemoved},
		{"another torrent", "v2" + hash, "", time.Minute, readsUnseen},
		{"an earlier try", hash, "", -time.Hour, readsUnseen},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, m := setup(t)
			sent := w.now()
			id := sentOnly(t, w, m)
			w.readerRow(t, tc.key, tc.altID, sent.Add(tc.after))
			missAll(w, m, missedSyncs+1)
			wantReason(t, w, id, tc.want)
		})
	}
}

// A season pack fetched a few episodes at a time stays "sent" both when it was
// never there and while it waits for its file list. With the reader on, its
// record tells the two apart; without it the pack may have been there.
func TestSeasonPackNeverSeen(t *testing.T) {
	for _, tc := range []struct {
		name         string
		reader, seen bool
		want         string
	}{
		{"never there", true, false, readsUnseen},
		{"seen by the reader", true, true, readsRemoved},
		{"no reader to tell", false, false, readsRemoved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, m, _ := packWindowWorld(t, false)
			sent := w.now()
			id := sentOnly(t, w, m)
			if d := w.download(t, id); d.PackFiles == nil || len(d.PackFiles) != 0 {
				t.Fatalf("not a pack waiting for its file list: %+v", d.PackFiles)
			}
			if tc.seen {
				w.readerRow(t, hash, "", sent.Add(time.Minute))
			}
			src := newFakeSource()
			if tc.reader {
				m.Sync = src
			}
			for i := range missedSyncs + 1 {
				w.advance(missWindow)
				// Rows are stamped by the real clock, and a view older than its row says nothing.
				src.set(SyncView{Items: map[string]Job{}, Complete: true, Fresh: true, ReadAt: time.Now().Add(time.Duration(i+1) * time.Second)})
				mustSync(t, context.Background(), m)
			}
			wantReason(t, w, id, tc.want)
		})
	}
}
