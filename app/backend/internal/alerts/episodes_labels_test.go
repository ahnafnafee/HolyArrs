package alerts

import (
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A live delete event holds its labels as []string, a stored one as []any;
// both name the episodes.
func TestEpisodesFromLabelsBothShapes(t *testing.T) {
	for _, v := range []any{[]string{"S01E02", "S01E03"}, []any{"S01E02", "S01E03"}} {
		got := episodesFromLabels(domain.Event{Data: map[string]any{"episodes": v}})
		if len(got) != 2 || got[0].Season != 1 || got[0].Number != 2 || got[1].Number != 3 {
			t.Fatalf("%T: %+v", v, got)
		}
	}
}
