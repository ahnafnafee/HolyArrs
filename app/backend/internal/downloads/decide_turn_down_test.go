package downloads

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

func TestTurnDownChecksCurrentDecision(t *testing.T) {
	for _, c := range []struct {
		name, change string
		status       int
	}{
		{"still paused", "", http.StatusAccepted},
		{"old history cleared", "UPDATE downloads SET release_id = NULL", http.StatusAccepted},
		{"resumed", "UPDATE slots SET state = 'downloading'", http.StatusConflict},
		{"choice removed", "UPDATE slots SET chosen_release_id = NULL", http.StatusConflict},
		{"choice replaced", "UPDATE slots SET chosen_release_id = (SELECT release_id FROM downloads)", http.StatusConflict},
		{"reason changed", "UPDATE slots SET last_reason = 'nothing could be placed'", http.StatusConflict},
		{"new decision", "UPDATE slots SET updated_at = '2030-01-01T00:00:00.000000000Z'", http.StatusConflict},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, m := setup(t)
			grabbed(t, w, m)
			retry := otherRelease(t, w)
			// The last Download is for a different Release than the paused retry.
			w.exec(t, "UPDATE downloads SET state = 'failed'")
			w.exec(t, "UPDATE slots SET state = 'needs_a_decision', active_download_id = NULL, last_reason = ?, chosen_release_id = ?",
				"not sent: "+errPausedRetry.Error(), retry)
			if c.change != "" {
				prev := BeforeDecide
				defer func() { BeforeDecide = prev }()
				BeforeDecide = func() { w.exec(t, c.change) }
			}
			web := &Web{Store: w.s, Downloads: m, Search: &sources.Searcher{Store: w.s}, Queue: jobs.New(w.s, jobs.Options{})}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/needs-decision/"+itoa(w.slotID)+"/decide", strings.NewReader(`{"action":"turn_down"}`))
			req.SetPathValue("id", itoa(w.slotID))
			req.Header.Set("Content-Type", "application/json")
			res := httptest.NewRecorder()
			web.decide(res, req)
			if res.Code != c.status {
				t.Errorf("status %d, want %d: %s", res.Code, c.status, res.Body.String())
			}
			var rejected, searches int
			if err := w.s.Read().QueryRow("SELECT count(*) FROM jobs WHERE kind = ?", jobs.KindSearchSlot).Scan(&searches); err != nil {
				t.Fatal(err)
			}
			if err := w.s.Read().QueryRow("SELECT count(*) FROM releases WHERE state = 'turned_down' AND id = ?", retry).Scan(&rejected); err != nil {
				t.Fatal(err)
			}
			want := 0
			if c.status == http.StatusAccepted {
				want = 1
			}
			if old, _ := w.releaseState(t); old == "turned_down" || rejected != want || searches != want {
				t.Fatalf("previous Release %q, retry turned down %d, searches %d", old, rejected, searches)
			}
		})
	}
}
