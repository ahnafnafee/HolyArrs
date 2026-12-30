package downloads

import (
	"context"
	"testing"
)

// A season pack that was the only download is removed and sent again. It
// reuses its row, so marks left from the first time would keep HolyArrs from
// putting its episodes in order.
func TestSamePackAgainIsOrderedAgain(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	setFile(w, 0, 1, 1)
	setFile(w, 1, 1, 1)
	look(t, w, m, id)
	if len(m.early) != 1 {
		t.Fatalf("marks while downloading: %d, want 1", len(m.early))
	}

	w.exec(t, "UPDATE downloads SET state = 'failed' WHERE id = ?", id)
	if _, err := m.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(m.early) != 0 {
		t.Fatalf("marks with nothing active: %d, want 0", len(m.early))
	}

	w.exec(t, "UPDATE downloads SET state = 'downloading' WHERE id = ?", id)
	for i := range 4 {
		setFile(w, i, 0, 1)
	}
	w.fake.steps = nil
	look(t, w, m, id)
	if len(w.fake.steps) == 0 {
		t.Fatal("the pack sent again got no episode order")
	}
}
