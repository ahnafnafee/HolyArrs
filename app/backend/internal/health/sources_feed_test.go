package health

import "testing"

func TestSourcesFeedWarning(t *testing.T) {
	w := newWorld(t)
	// Enabled auto-search Source with feed off warns when no enabled Source watches its feed.
	w.exec(t, `INSERT INTO sources (created_at, created_by, updated_at, updated_by, name, protocol, format, url, use_for, kinds, categories, limits, priority, state, extra)
		VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', 'NoFeed', 'torrent', 'torznab', 'http://x/api', '{"feed":false,"auto_search":true,"hand_search":true}', '[]', '{}', '{}', 25, 'enabled', '{}')`)
	if c := w.run(t)["sources:feed"]; c.State != Warning {
		t.Fatalf("expected feed warning, got %+v", c)
	}

	// Pausing the Source clears the warning.
	w.exec(t, "UPDATE sources SET state = 'disabled'")
	if c, ok := w.run(t)["sources:feed"]; ok {
		t.Fatalf("paused Source should not trigger feed warning, got %+v", c)
	}

	// Adding an enabled Source with feed on clears the warning even if NoFeed is enabled.
	w.exec(t, "UPDATE sources SET state = 'enabled'")
	w.exec(t, `INSERT INTO sources (created_at, created_by, updated_at, updated_by, name, protocol, format, url, use_for, kinds, categories, limits, priority, state, extra)
		VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', 'WithFeed', 'torrent', 'torznab', 'http://y/api', '{"feed":true,"auto_search":false,"hand_search":false}', '[]', '{}', '{}', 25, 'enabled', '{}')`)
	if c, ok := w.run(t)["sources:feed"]; ok {
		t.Fatalf("expected no feed warning when a feed Source is enabled, got %+v", c)
	}

	if c, ok := w.run(t)["sources:auto"]; ok {
		t.Fatalf("NoFeed searches on its own, got %+v", c)
	}

	// Only feed-only Sources on: the search warning shows, the feed one does not.
	w.exec(t, "UPDATE sources SET state = 'disabled' WHERE name = 'NoFeed'")
	got := w.run(t)
	if c := got["sources:auto"]; c.State != Warning {
		t.Fatalf("expected automatic search warning, got %+v", c)
	}
	if c, ok := got["sources:feed"]; ok {
		t.Fatalf("WithFeed watches its list, got %+v", c)
	}

	// No Source on at all: neither warning (the empty list has its own hint).
	w.exec(t, "UPDATE sources SET state = 'disabled'")
	got = w.run(t)
	if _, ok := got["sources:auto"]; ok {
		t.Fatal("no Sources on should not warn about search")
	}
	if _, ok := got["sources:feed"]; ok {
		t.Fatal("no Sources on should not warn about the feed")
	}
}
