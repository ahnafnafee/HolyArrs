package sources

import (
	"context"
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A pack turned down as a whole is not picked again for any episode, also when it
// was or is turned down for one episode alone.
func TestPackTurnedDownWholeStaysDown(t *testing.T) {
	const name = "Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL"
	for order, oneFirst := range map[string]bool{"one episode, then whole": true, "whole, then one episode": false} {
		t.Run(order, func(t *testing.T) {
			ts := &tvServer{answer: func(url.Values) []string { return []string{name} }}
			f := seedShow(t, ts.start(t), nil)
			ctx := context.Background()
			sr := &Searcher{Store: f.s}
			season := func(choose bool) {
				t.Helper()
				j := runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "choose": choose})
				if j.State != "done" {
					t.Fatalf("search %s: %+v", j.State, j.Error)
				}
			}
			season(false)
			pack := relByName(t, f.fixture, name)
			slots := []int64{f.slots["S01E02"], 0}
			if !oneFirst {
				slots = []int64{0, f.slots["S01E02"]}
			}
			for _, id := range slots {
				if err := sr.TurnDownFor(ctx, pack.ID, id, "bad audio", domain.System); err != nil {
					t.Fatal(err)
				}
			}
			season(true)
			var chosen int
			if err := f.s.Read().QueryRow("SELECT count(*) FROM slots WHERE state = 'chosen'").Scan(&chosen); err != nil {
				t.Fatal(err)
			}
			if chosen > 0 {
				t.Errorf("the turned-down pack was chosen for %d episodes", chosen)
			}
		})
	}
}
