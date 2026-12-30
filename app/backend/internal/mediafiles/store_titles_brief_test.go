package mediafiles

import (
	"context"
	"database/sql"
	"maps"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// Asked by id, only those movies' slots are read; nil reads every movie's.
func TestBriefSlotStatesReadsAskedTitlesOnly(t *testing.T) {
	t.Parallel()
	s, _ := openTest(t, database.Options{})
	a := statsFile(t, s, "movie", "Alpha", Quality{}, map[string]any{})
	b := statsFile(t, s, "movie", "Beta", Quality{}, map[string]any{}, map[string]any{})
	// Beta's second Slot waits, so the read's order shows in its states.
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE slots SET state = ? WHERE id = (SELECT max(s.id) FROM slots s
			JOIN items i ON i.id = s.item_id WHERE i.title_id = ?)`, string(SlotWanted), b)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	c := statsFile(t, s, "movie", "Gamma", Quality{}, map[string]any{})
	d := statsFile(t, s, "show", "Delta", Quality{}, map[string]any{})
	keys := func(ids []int64) []int64 {
		got, err := briefSlotStates(context.Background(), s, ids)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Sorted(maps.Keys(got))
	}
	if got := keys(nil); !slices.Equal(got, []int64{a, b, c}) {
		t.Fatalf("whole library: slots of %v, want %v", got, []int64{a, b, c})
	}
	if got := keys([]int64{a, b, d}); !slices.Equal(got, []int64{a, b}) {
		t.Fatalf("asked %v with the show Delta: slots of %v, want %v", []int64{a, b, d}, got, []int64{a, b})
	}
	if got := keys([]int64{}); len(got) != 0 {
		t.Fatalf("asked none: slots of %v", got)
	}
	beta, err := briefSlotStates(context.Background(), s, []int64{b})
	if err != nil {
		t.Fatal(err)
	}
	var states []string
	for _, slot := range beta[b] {
		states = append(states, slot.State)
	}
	if want := []string{string(SlotInLibrary), string(SlotWanted)}; !slices.Equal(states, want) {
		t.Fatalf("Beta slots %v, want %v in slot order", states, want)
	}
}
