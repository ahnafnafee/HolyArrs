package main

import (
	"context"
	"database/sql"
	"slices"
	"testing"
)

// Release review of #1521 and #1522, through the real app: who sees the
// decision and trailer tools, and the decide route's own rule for a
// person who may not manage the Library.
func TestMCPDecideAndTrailersThroughTheApp(t *testing.T) {
	f := newAIFix(t)
	f.turnOn(true)
	// The route itself refuses a member without Manage Library, whatever
	// the tool does: their own sign-in gets 403.
	if st, body := f.call(f.mem, f.memCSRF, "", "POST", "/api/v1/needs-decision/1/decide", `{"action":"search"}`); st != 403 {
		t.Fatalf("member decide route: %d %s", st, body)
	}
	// The member's key sees neither decision tool, and calling one by
	// name is refused in plain words.
	names := f.toolNames(f.memKey)
	if slices.Contains(names, "decide") || slices.Contains(names, "needs_decision") {
		t.Fatalf("member sees decision tools: %v", names)
	}
	if !slices.Contains(names, "trailers") {
		t.Fatalf("member does not see trailers: %v", names)
	}
	for _, args := range []string{`{"slot_id":1,"action":"search"}`, `{"slot_id":1,"action":"import","replace":true}`} {
		if m, msg := f.tool(f.memKey, "decide", args); m != nil || msg == "" {
			t.Fatalf("member decide %s went ahead: %v", args, m)
		}
	}
	// The owner's key sees all three; a slot that needs nothing is
	// refused, and nothing is written.
	names = f.toolNames(f.ownKey)
	for _, n := range []string{"decide", "needs_decision", "trailers"} {
		if !slices.Contains(names, n) {
			t.Fatalf("owner misses %s: %v", n, names)
		}
	}
	if m, msg := f.tool(f.ownKey, "decide", `{"slot_id":999999,"action":"search"}`); m != nil || msg == "" {
		t.Fatalf("decide on no slot: %v", m)
	}
	if m, msg := f.tool(f.ownKey, "trailers", `{"titles":[{"kind":"movie","tmdb_id":"603"}]}`); m == nil && msg == "" {
		t.Fatal("trailers gave neither an answer nor a reason")
	}
	// Given Manage Library, the member's key sees the decision tools.
	if err := f.s.WriteCore(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE users SET perms = '["ask","settings","manage_library"]' WHERE name = 'ana'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if names = f.toolNames(f.memKey); !slices.Contains(names, "decide") {
		t.Fatalf("member with Manage Library misses decide: %v", names)
	}
	// A Kid account never sees trailers (the route refuses them all).
	if err := f.s.WriteCore(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE users SET max_rating = 'PG' WHERE name = 'ana'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if names = f.toolNames(f.memKey); slices.Contains(names, "trailers") {
		t.Fatalf("Kid sees trailers: %v", names)
	}
}
