package health

import (
	"context"
	"testing"
)

// A Downloader that answers again turns its row OK and "Fixed" at once; one
// still failing gets no closer to an Alert from it.
func TestRecovered(t *testing.T) {
	w := newWorld(t)
	w.addDownloader(t, "Back", "unreachable")
	w.addDownloader(t, "Down", "ok")
	w.run(t)
	w.run(t) // "Back" is confirmed broken
	w.exec(t, "UPDATE downloaders SET state = 'unreachable' WHERE name = 'Down'")
	w.run(t) // "Down" has failed once
	before := len(w.events(t))
	w.exec(t, "UPDATE downloaders SET state = 'ok' WHERE name = 'Back'")

	w.e.run.Lock()
	w.e.Recovered(context.Background(), "downloader")
	// A Settings read before the saved check changes can still see the failure.
	w.e.Status.answer = &StatusAnswer{}
	w.e.run.Unlock()
	w.e.Wait()
	if w.e.Status.answer != nil {
		t.Fatal("downloader recovery kept the stale Settings answer")
	}
	cs, err := List(context.Background(), w.s)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, c := range cs {
		switch c.Key {
		case "downloader:1":
			seen++
			if c.State != OK || c.Confirmed != OK {
				t.Fatalf("recovered row %+v", c)
			}
		case "downloader:2":
			seen++
			if c.Streak != 1 || c.Confirmed != OK {
				t.Fatalf("still-failing row moved %+v", c)
			}
		}
	}
	if seen != 2 || len(w.events(t)) != before+1 {
		t.Fatalf("rows %d, events %d after %d", seen, len(w.events(t)), before)
	}
}
