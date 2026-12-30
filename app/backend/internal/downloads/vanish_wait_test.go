package downloads

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

func wantWaiting(t *testing.T, w *world, sid int64, when string) {
	t.Helper()
	var sl mediafiles.Slot
	if err := database.Get(context.Background(), w.s.Read(), "slots", sid, &sl); err != nil {
		t.Fatal(err)
	}
	if sl.State != mediafiles.SlotNeedsADecision || sl.LastReason == nil || !strings.HasSuffix(*sl.LastReason, "; not replaced (setting)") {
		reason := ""
		if sl.LastReason != nil {
			reason = *sl.LastReason
		}
		t.Fatalf("%s: slot %d is %s (%s)", when, sid, sl.State, reason)
	}
}

// With replacing off a title whose download was removed in the Downloader waits
// for a person, however many syncs go by.
func TestRemovedDownloadKeepsWaitingWhenNotReplaced(t *testing.T) {
	for _, tc := range []struct {
		name   string
		listed bool
		change string
	}{
		{"movie", true, ""},
		{"movie never listed", false, ""},
		{"episode", true, "UPDATE titles SET kind = 'show'; UPDATE items SET kind = 'episode', numbers = '{\"season\":1,\"episode\":1}'"},
		{"track", true, "UPDATE titles SET kind = 'artist'; UPDATE items SET kind = 'track', numbers = '{}'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w, m := setup(t)
			w.setting(t, SettingReplaceVanished, "false")
			for _, q := range strings.Split(tc.change, "; ") {
				if q != "" {
					w.exec(t, q)
				}
			}
			if tc.listed {
				grabbed(t, w, m)
				w.fake.drop(hash)
			} else if _, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System); err != nil {
				t.Fatal(err)
			}
			missAll(w, m, missedSyncs)
			wantWaiting(t, w, w.slotID, "once noticed")
			for n := range 4 {
				missAll(w, m, 1)
				wantWaiting(t, w, w.slotID, fmt.Sprintf("sync %d after it", n+1))
			}
			if len(w.failedSlots) != 0 || w.release(t).State == "turned_down" {
				t.Fatalf("searched %v, release %s", w.failedSlots, w.release(t).State)
			}
			if unseen := strings.HasPrefix(*w.slot(t).LastReason, "never seen in "); unseen == tc.listed {
				t.Fatalf("reason %q", *w.slot(t).LastReason)
			}
			list, err := (&Web{Store: w.s, Downloads: m}).decisions(context.Background(), w.slotID)
			if err != nil || len(list) != 1 || list[0].Why != "not_replaced" || list[0].DownloadID == nil || list[0].ReleaseID == nil {
				t.Fatalf("card %+v %v", list, err)
			}
		})
	}
}

// Every episode of a removed pack waits, on one card.
func TestRemovedPackKeepsWaitingWhenNotReplaced(t *testing.T) {
	t.Parallel()
	w, m, slots := packWindowWorld(t, false)
	w.setting(t, SettingReplaceVanished, "false")
	sentTo := slots[:2]
	if _, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System); err != nil {
		t.Fatal(err)
	}
	missAll(w, m, missedSyncs+3)
	for _, sid := range sentTo {
		wantWaiting(t, w, sid, "pack")
	}
	list, err := (&Web{Store: w.s, Downloads: m}).decisions(context.Background(), w.slotID)
	if err != nil || len(list) != 1 || len(list[0].PackSlotIDs) != len(sentTo) {
		t.Fatalf("card %+v %v", list, err)
	}
}

// The person settles the waiting card: search again, turn the Release down, stop
// looking or pick a Release.
func TestWaitingRemovedDownloadCanBeSettled(t *testing.T) {
	waiting := func(t *testing.T) (*world, *Manager, *Web) {
		t.Helper()
		w, m := setup(t)
		w.setting(t, SettingReplaceVanished, "false")
		grabbed(t, w, m)
		w.fake.drop(hash)
		missAll(w, m, missedSyncs+2)
		wantWaiting(t, w, w.slotID, "before the choice")
		return w, m, &Web{Store: w.s, Downloads: m, Search: &sources.Searcher{Store: w.s}, Queue: jobs.New(w.s, jobs.Options{})}
	}
	for action, status := range map[string]int{"search": http.StatusAccepted, "turn_down": http.StatusAccepted, "stop": http.StatusOK} {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			w, m, web := waiting(t)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/needs-decision/"+itoa(w.slotID)+"/decide", strings.NewReader(`{"action":"`+action+`"}`))
			req.SetPathValue("id", itoa(w.slotID))
			req.Header.Set("Content-Type", "application/json")
			res := httptest.NewRecorder()
			web.decide(res, req)
			if res.Code != status {
				t.Fatalf("status %d: %s", res.Code, res.Body.String())
			}
			var searches int
			if err := w.s.Read().QueryRow("SELECT count(*) FROM jobs WHERE kind = ?", jobs.KindSearchSlot).Scan(&searches); err != nil {
				t.Fatal(err)
			}
			if action == "stop" {
				missAll(w, m, 2)
				if sl := w.slot(t); sl.State != mediafiles.SlotWanted || searches != 0 || !strings.HasPrefix(*sl.LastReason, "stopped looking") {
					t.Fatalf("slot %s %v, searches %d", sl.State, *sl.LastReason, searches)
				}
				return
			}
			if searches != 1 || (w.release(t).State == "turned_down") != (action == "turn_down") {
				t.Fatalf("searches %d, release %s", searches, w.release(t).State)
			}
		})
	}
	t.Run("pick", func(t *testing.T) {
		t.Parallel()
		w, _, web := waiting(t)
		if _, err := web.Search.Choose(context.Background(), otherRelease(t, w), w.slotID, true, domain.System); err != nil {
			t.Fatal(err)
		}
		if sl := w.slot(t); sl.State != mediafiles.SlotChosen {
			t.Fatalf("slot %s", sl.State)
		}
	})
}
