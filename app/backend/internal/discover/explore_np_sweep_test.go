package discover

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A New & Popular page's key carries its day: past days' pages are dropped
// when a new one is kept, not left until 500 have piled up.
func TestNewPagesDropPastDays(t *testing.T) {
	t.Parallel()
	c := &newPageCache{pages: map[string]newPageEntry{
		"old":   {at: time.Now().Add(-newPageTTL - time.Minute)},
		"fresh": {at: time.Now().Add(-time.Minute)},
	}}
	c.put("new", newPage{})
	if _, ok := c.pages["old"]; ok {
		t.Fatal("a past day's page was kept")
	}
	if _, ok := c.pages["fresh"]; !ok {
		t.Fatal("a fresh page was dropped")
	}
	if _, ok := c.get("new"); !ok {
		t.Fatal("the new page is not served")
	}
}

func newRowsTestSetup(t *testing.T, partOn func(parts.Part) bool) (*Handlers, *http.Request) {
	t.Helper()
	ResetNewPages()
	t.Cleanup(ResetNewPages)

	s := homeStore(t)
	err := s.Write(context.Background(), func(tx *sql.Tx) error {
		if _, txErr := tx.Exec(`INSERT INTO users (id, name, role, state, created_at, updated_at, created_by, updated_by, password_hash) VALUES (7, 'member', 'member', 'active', 't', 't', '"system"', '"system"', '')`); txErr != nil {
			return txErr
		}
		_, txErr := tx.Exec(`INSERT INTO explore_prefs (member_id, services, region) VALUES (7, '8|9', 'us')`)
		return txErr
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	hd := &Handlers{
		Deps: Deps{
			Store:   s,
			Explore: &Explore{Clock: func() time.Time { return now }},
			KidMax:  func(*http.Request) metadata.View { return metadata.View{} },
			PartOn:  partOn,
		},
	}
	req := httptest.NewRequest("GET", "/api/v1/explore/new?type=all", nil)
	return hd, req
}

func TestNewRowsCacheHitSkipsHousehold(t *testing.T) {
	hd, req := newRowsTestSetup(t, func(parts.Part) bool {
		t.Fatal("PartOn called on cache hit")
		return false
	})

	key := "7|all||US|8|9|2026-12-17"
	newPages.put(key, newPage{key: key, picked: true})

	pg, building := hd.newRows(context.Background(), req, 7, "all")
	if building {
		t.Fatal("building = true on cache hit")
	}
	if pg.key != key || !pg.picked {
		t.Fatalf("got key=%q picked=%v, want key=%q picked=true", pg.key, pg.picked, key)
	}
}

func TestNewRowsCacheMissUsesExplorePrefs(t *testing.T) {
	hd, req := newRowsTestSetup(t, func(parts.Part) bool { return false })

	pg, building := hd.newRows(context.Background(), req, 7, "all")
	if building {
		t.Fatal("building = true when no kinds are on")
	}
	wantKey := "7|all||US|8|9|2026-12-17"
	if pg.key != wantKey || !pg.picked {
		t.Fatalf("got key=%q picked=%v, want key=%q picked=true", pg.key, pg.picked, wantKey)
	}
}

// A member who changes their streaming services gets a page built for the
// new ones, not the one kept for the old ones.
func TestNewRowsServicesChangeMisses(t *testing.T) {
	hd, req := newRowsTestSetup(t, func(parts.Part) bool { return false })

	first, _ := hd.newRows(context.Background(), req, 7, "all")
	err := hd.Store.Write(context.Background(), func(tx *sql.Tx) error {
		_, txErr := tx.Exec(`UPDATE explore_prefs SET services = '337' WHERE member_id = 7`)
		return txErr
	})
	if err != nil {
		t.Fatal(err)
	}
	second, _ := hd.newRows(context.Background(), req, 7, "all")
	if second.key == first.key {
		t.Fatalf("services changed but the kept page %q is served", first.key)
	}
}
