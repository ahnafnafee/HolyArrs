package shows

import (
	"context"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// Counting a show's wanted episodes reads its own slots, never every wanted slot in the Library (#1982).
func TestCountWantedStartsFromTheTitle(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	rows, err := s.Read().QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+countWantedSQL, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if len(plan) == 0 {
		t.Fatal("no plan")
	}
	for _, step := range plan {
		if strings.Contains(step, "slots_state") {
			t.Fatalf("the plan walks every slot by state:\n%s", strings.Join(plan, "\n"))
		}
	}
}
