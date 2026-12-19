package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A failed first lookup can leave the add's confirmation as the only view
// of a torrent the owner might have resumed since the earlier stall.
func TestQbitRetryAfterMissedLookup(t *testing.T) {
	for _, tc := range []struct {
		lookup string
		reply  int
	}{
		{"info", http.StatusConflict},
		{"files", http.StatusConflict},
		{"info", http.StatusOK}, // older clients answer Fails.
		{"info", http.StatusServiceUnavailable},
	} {
		for _, state := range []string{"stoppedDL", "downloading"} {
			t.Run(tc.lookup+"/"+http.StatusText(tc.reply)+"/"+state, func(t *testing.T) {
				t.Parallel()
				w, m := setup(t)
				old := w.oldRow(t, 1, hash, "failed")
				w.exec(t, "UPDATE downloads SET slot_ids=json_array(?), state_reason=? WHERE id=?", w.slotID, StallPrefix+"24 hours", old)
				w.exec(t, "UPDATE releases SET link_ref=?", "magnet:?xt=urn:btih:"+hash)
				w.fake.set(hash, map[string]any{"category": "holyarrs", "state": state})
				var missed atomic.Bool
				var adds atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
					switch r.URL.Path {
					case "/api/v2/torrents/" + tc.lookup:
						if !missed.Swap(true) {
							rw.WriteHeader(http.StatusServiceUnavailable)
							return
						}
					case "/api/v2/torrents/add":
						adds.Add(1)
						rw.WriteHeader(tc.reply)
						if tc.reply == http.StatusOK {
							_, _ = rw.Write([]byte("Fails."))
						}
						return
					}
					w.fake.ServeHTTP(rw, r)
				}))
				defer srv.Close()
				w.exec(t, "UPDATE downloaders SET url=?", srv.URL)

				ctx := context.Background()
				run := grabRun(w, 2)
				if err := m.HandleGrab(ctx, run); err != nil {
					t.Fatal(err)
				}
				if !missed.Load() || adds.Load() != 1 || len(w.fake.steps) != 0 {
					t.Fatalf("missed lookup %t, adds %d, changes %v", missed.Load(), adds.Load(), w.fake.steps)
				}
				if a, err := unfinishedAttempt(ctx, w.s.Read(), w.relID, w.slotID); err != nil || a != nil {
					t.Fatalf("unfinished attempt %v, error %v", a, err)
				}
				id, _ := run.Result()["download_id"].(int64)
				if state == "downloading" {
					w.wantResent(t, id, old)
					return
				}
				sl := w.slot(t)
				if id != 0 || sl.State != mediafiles.SlotNeedsADecision || sl.ActiveDownloadID != nil || sl.LastReason == nil || !strings.Contains(*sl.LastReason, "paused") {
					t.Fatalf("paused torrent left slot %s, result %v", sl.State, run.Result())
				}
				if w.countDownloads(t) != 1 || w.download(t, old).State != "failed" {
					t.Fatal("paused torrent started a new download")
				}
			})
		}
	}
}
