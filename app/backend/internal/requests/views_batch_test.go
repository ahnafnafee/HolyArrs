package requests

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

func explainRequestsPlan(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN %q: %v", query, err)
	}
	defer rows.Close()
	var parts []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		parts = append(parts, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(parts, " | ")
}

func TestRequestsViewsBatchQueryPlans(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	db := r.svc.Store.Read()

	titlePlan := explainRequestsPlan(t, db, viewsTitleStatesBatchSQL, "[1,2,3]")
	if !strings.Contains(titlePlan, "SEARCH titles USING INTEGER PRIMARY KEY") || strings.Contains(titlePlan, "SCAN titles") {
		t.Errorf("viewsTitleStatesBatchSQL should PK-search titles, got: %s", titlePlan)
	}
	// Each person's whole Plex watchlist was read again for every request they
	// made: seconds on a page with many requests and long watchlists.
	if p := explainRequestsPlan(t, db, viewsPeopleBatchSQL, "[1,2,3]"); strings.Contains(p, "CORRELATED") {
		t.Errorf("viewsPeopleBatchSQL should read the watchlists once, got: %s", p)
	}
}

func TestAddAlsoDeclinedBatchNoTurnedDownFastPath(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	if _, err := r.svc.Ask(ctx, r.ana, "693134"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Ask(ctx, r.ana, "900002"); err != nil {
		t.Fatal(err)
	}
	vs, err := r.svc.Views(ctx, "1=1")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 2 {
		t.Fatalf("got %d views, want 2", len(vs))
	}
	r.svc.AddAlsoDeclined(ctx, vs)
	for i, v := range vs {
		if v.AlsoDeclined == nil {
			t.Fatalf("view %d: AlsoDeclined nil after AddAlsoDeclined", i)
		}
		if len(*v.AlsoDeclined) != 0 {
			t.Fatalf("view %d: expected empty AlsoDeclined, got %+v", i, *v.AlsoDeclined)
		}
	}
}
