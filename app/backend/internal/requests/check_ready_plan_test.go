package requests

import (
	"context"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// The ready check looks at each asked title's own slots, never every slot by state: on a large Library that order took about 20 s (#1982).
func TestCheckReadyStartsFromTheTitle(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	rows, err := s.Read().QueryContext(context.Background(), "EXPLAIN QUERY PLAN SELECT id FROM asks WHERE "+checkReadySQL)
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
