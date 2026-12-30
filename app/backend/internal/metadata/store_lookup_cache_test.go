package metadata

import (
	"context"
	"database/sql"
	"strconv"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// TestLookupCacheExpiry: a body is answered until its expiry, replaced by
// a newer Put, and expired rows are dropped by later Puts.
func TestLookupCacheExpiry(t *testing.T) {
	s, _ := openTest(t, database.Options{})
	ctx := context.Background()
	c := LookupCache{Store: s}
	now := time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC)
	if _, ok, err := c.Get(ctx, "k", now); ok || err != nil {
		t.Fatalf("empty cache: %v %v", ok, err)
	}
	if err := c.Put(ctx, "k", []byte("one"), now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if b, ok, err := c.Get(ctx, "k", now.Add(59*time.Minute)); !ok || err != nil || string(b) != "one" {
		t.Fatalf("hit: %q %v %v", b, ok, err)
	}
	if _, ok, _ := c.Get(ctx, "k", now.Add(time.Hour)); ok {
		t.Fatal("answered at its expiry")
	}
	if err := c.Put(ctx, "k", []byte("two"), now, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if b, ok, _ := c.Get(ctx, "k", now.Add(90*time.Minute)); !ok || string(b) != "two" {
		t.Fatalf("replaced: %q %v", b, ok)
	}
	if err := c.Put(ctx, "other", []byte("x"), now.Add(3*time.Hour), now.Add(4*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.Read().QueryRow("SELECT count(*) FROM lookup_cache").Scan(&n); err != nil || n != 1 {
		t.Fatalf("expired rows left: %d %v", n, err)
	}
}

func TestLookupCacheGetMany(t *testing.T) {
	s, _ := openTest(t, database.Options{})
	ctx := context.Background()
	c := LookupCache{Store: s}
	now := time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC)
	if got, err := c.GetMany(ctx, nil, now); err != nil || len(got) != 0 {
		t.Fatalf("empty keys: %v %v", got, err)
	}
	// Put >400 keys so chunking is exercised, plus one expired key.
	keys := make([]string, 0, 412)
	for i := range 410 {
		k := "title_text|movie|" + strconv.Itoa(i+1)
		keys = append(keys, k)
		if err := c.Put(ctx, k, []byte(strconv.Itoa(i+1)), now, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Put(ctx, "title_text|movie|expired", []byte("old"), now, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	keys = append(keys, "title_text|movie|expired", "title_text|movie|missing")
	got, err := c.GetMany(ctx, keys, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 410 || string(got["title_text|movie|1"]) != "1" || string(got["title_text|movie|410"]) != "410" {
		t.Fatalf("got %d entries: first=%q last=%q", len(got), got["title_text|movie|1"], got["title_text|movie|410"])
	}
	if _, ok := got["title_text|movie|expired"]; ok {
		t.Fatal("returned expired row")
	}
	if _, ok := got["title_text|movie|missing"]; ok {
		t.Fatal("returned missing row")
	}
}

func openTest(t *testing.T, opts database.Options) (*database.Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := database.Open(dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, dir
}

// TestLookupCacheKeepsHomeTag: saving or trimming provider answers keeps the
// Home revision, so the kept Home and filter counts stay valid, while a write
// to library data still moves it.
func TestLookupCacheKeepsHomeTag(t *testing.T) {
	s, _ := openTest(t, database.Options{})
	ctx := context.Background()
	c := LookupCache{Store: s}
	now := time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC)
	before := s.HomeTag()
	if before == "" {
		t.Fatal("missing initial Home revision")
	}
	for i := range 3 {
		if err := c.Put(ctx, "details|movie|"+strconv.Itoa(i), []byte("{}"), now, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.TrimKind(ctx, "details", 1); err != nil {
		t.Fatal(err)
	}
	if got := s.HomeTag(); got != before {
		t.Fatalf("a lookup save moved the Home revision: %q, was %q", got, before)
	}
	// Saved through the same bookkeeping write as a lookup, a change to another
	// table still moves it.
	if err := s.WriteBookkeeping(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM lookup_cache"); err != nil {
			return err
		}
		return database.PutSetting(tx, "this_app", "home_tag_test", "1", database.System, now)
	}); err != nil {
		t.Fatal(err)
	}
	if got := s.HomeTag(); got == before {
		t.Fatal("a write that also changed settings kept the Home revision")
	}
}
