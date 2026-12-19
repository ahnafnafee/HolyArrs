package downloads

import (
	"context"
	"database/sql"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A Slot waiting after a failed download must let it go when the person clears
// that row, unless they chose Block it only.
func TestClearingAFailedDownloadLetsItsSlotGo(t *testing.T) {
	for name, c := range map[string]struct {
		choice RemoveChoice
		kept   bool
	}{
		"block and search": {RemoveChoice{TurnDown: true, SearchAgain: true}, false},
		"do not block":     {RemoveChoice{}, false},
		"block only":       {RemoveChoice{TurnDown: true}, true},
	} {
		for _, state := range []string{"wanted", "better_wanted", "failed", "searching"} {
			t.Run(name+"/"+state, func(t *testing.T) {
				w, m := setup(t)
				letChange(t, m)
				id := grabbed(t, w, m)
				if err := m.MarkFailed(context.Background(), id, domain.Actor{Kind: "user", ID: 1}, "luis"); err != nil {
					t.Fatal(err)
				}
				execQ(t, m, "UPDATE slots SET state = '"+state+"' WHERE id = ?", w.slotID)
				if err := m.Remove(context.Background(), id, c.choice, domain.System, "luis"); err != nil {
					t.Fatal(err)
				}
				if got := w.slot(t).ActiveDownloadID != nil; got != c.kept {
					t.Fatalf("still tied %v, want %v", got, c.kept)
				}
			})
		}
	}
}

func execQ(t *testing.T, m *Manager, q string, args ...any) {
	t.Helper()
	if err := m.Store.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
		t.Fatal(err)
	}
}
