package metadata

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"
)

func explainLookupPlan(t *testing.T, db *sql.DB, query string, args ...any) string {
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

// A trim reads only its own kind, through the key's index.
func TestLookupCacheTrimKindUsesKeyIndex(t *testing.T) {
	t.Parallel()
	_, s := usageCache(t)
	plan := explainLookupPlan(t, s.Read(), pastKeepSQL, "extras|", "extras}", 20000)
	if !strings.Contains(plan, "(key>? AND key<?)") || strings.Contains(plan, "SCAN lookup_cache") {
		t.Errorf("reads more than its kind: %s", plan)
	}
}

func TestLookupCacheTrimKind(t *testing.T) {
	t.Parallel()
	c, s := usageCache(t)
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Second)
	put := func(k string, age int) {
		t.Helper()
		if err := c.Put(ctx, k, []byte(`{}`), base.Add(-time.Duration(age)*time.Second), base.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	has := func(k string) bool { _, ok, _ := c.Get(ctx, k, base); return ok }
	// trim keeps n of the kind and checks what is left of it.
	trim := func(keep, want int) {
		t.Helper()
		if err := c.TrimKind(ctx, "extras", keep); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := s.Read().QueryRow("SELECT count(*) FROM lookup_cache WHERE key >= 'extras|' AND key < 'extras}'").Scan(&n); err != nil || n != want {
			t.Fatalf("keep %d: %d left, %v; want %d", keep, n, err, want)
		}
	}
	trim(5, 0) // nothing stored
	// More than two batches, the newest first, with keys of every sort.
	const total = 2*trimBatch + 7
	put("extras|", 0)
	put("extras|\xff", 1)
	put("extras|映画🎬", 2)
	for i := 3; i < total; i++ {
		put(fmt.Sprintf("extras|movie:%d", i), i)
	}
	others := []string{"EXTRAS|1", "extra|1", "extras}|1", "extras", "wiki|1"}
	for _, k := range others {
		put(k, 9999)
	}
	trim(total, total)
	trim(4, 4)
	for _, k := range []string{"extras|", "extras|\xff", "extras|映画🎬", "extras|movie:3"} {
		if !has(k) {
			t.Errorf("%q is one of the newest and went", k)
		}
	}
	trim(0, 0)
	for _, k := range others {
		if !has(k) {
			t.Errorf("%q is another kind and went", k)
		}
	}
}
