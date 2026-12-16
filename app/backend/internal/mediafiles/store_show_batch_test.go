package mediafiles

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

func TestShowEpisodeRowsSelectsVersionBeforeReadingEpisodes(t *testing.T) {
	store, _ := openTest(t, database.Options{})
	rows, err := store.Read().QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+showEpisodeRowsSQL, "[1,2]")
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
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	details := strings.Join(plan, "\n")
	lastVersionLookup := strings.LastIndex(details, "CORRELATED SCALAR SUBQUERY")
	episodes := strings.Index(details, "SEARCH i USING")
	if lastVersionLookup < 0 || episodes < 0 || lastVersionLookup > episodes || !strings.Contains(details, "MATERIALIZE main_versions") {
		t.Fatalf("preferred version must be selected per show before reading episodes:\n%s", details)
	}
}
