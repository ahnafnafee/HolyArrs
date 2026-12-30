package discover

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func insertCountsShow(t *testing.T, s *database.Store, name string, airDate time.Time, state mediafiles.SlotState) int64 {
	t.Helper()
	var slotID int64
	err := s.Write(t.Context(), func(tx *sql.Tx) error {
		ti := mediafiles.Title{
			Kind:           "show",
			Name:           name,
			SortName:       name,
			MetadataSource: "tvmaze",
			WhyAdded:       "by_hand",
			State:          "active",
			NewPartsPolicy: "all",
			ReleaseGate:    "released",
			GateDriver:     "none",
			Status:         "released",
		}
		if _, err := database.Insert(tx, "titles", &ti, domain.System); err != nil {
			return err
		}
		v := mediafiles.Version{
			TitleID:         ti.ID,
			Label:           "Main",
			IsMain:          true,
			LibraryFolderID: 1,
			PickRulesID:     1,
			FolderName:      name,
		}
		if _, err := database.Insert(tx, "versions", &v, domain.System); err != nil {
			return err
		}
		one := 1
		p := mediafiles.Part{
			TitleID:      ti.ID,
			Kind:         "season",
			Number:       &one,
			Name:         "Season 1",
			KeepUpToDate: true,
			Included:     true,
		}
		if _, err := database.Insert(tx, "parts", &p, domain.System); err != nil {
			return err
		}
		it := mediafiles.Item{
			TitleID:      ti.ID,
			PartID:       &p.ID,
			Kind:         "episode",
			KeepUpToDate: true,
			AirDate:      &airDate,
		}
		if _, err := database.Insert(tx, "items", &it, domain.System); err != nil {
			return err
		}
		sl := mediafiles.Slot{
			ItemID:    it.ID,
			VersionID: v.ID,
			State:     state,
		}
		if _, err := database.Insert(tx, "slots", &sl, domain.System); err != nil {
			return err
		}
		slotID = sl.ID
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return slotID
}

func countQueryHook(h *Handlers, calls *atomic.Int32, extra func(ctx context.Context)) {
	h.libCounts.query = func(ctx context.Context, db *sql.DB, where string, args []any, nowStr string, kinds []string) (map[string]homeLibraryKind, string, error) {
		calls.Add(1)
		if extra != nil {
			extra(ctx)
		}
		return homeLibraryCountsWithNextAir(ctx, db, where, args, nowStr, kinds)
	}
}

func TestHomeLibraryCountsCacheLifecycle(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	h := testHandlers(s, metadata.Lab())
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	slotID := insertCountsShow(t, s, "Show A", base.Add(-time.Hour), "better_wanted")

	var calls atomic.Int32
	countQueryHook(h, &calls, nil)

	kinds := []string{"movie", "show", "artist"}
	where, args := homeWhere(kinds, metadata.View{})

	// 1. First read populates the cache; minute rollover with same LibraryTag hits.
	got1, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base, kinds, metadata.View{})
	if err != nil {
		t.Fatal(err)
	}
	got2, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base.Add(2*time.Minute), kinds, metadata.View{})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 query across minute rollover, got %d", calls.Load())
	}
	if got1["show"] != got2["show"] || got2["show"].Better != 1 {
		t.Fatalf("unexpected counts across hit: got1=%+v got2=%+v", got1["show"], got2["show"])
	}

	// 2. Bookkeeping write leaves LibraryTag unchanged, so cache still hits.
	if err := s.WriteBookkeeping(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO jobs (created_at,created_by,updated_at,updated_by,kind,run_after,asked_by)
			VALUES ('2026-06-01','{}','2026-06-01','{}','fixture','2026-06-01','{}')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base.Add(3*time.Minute), kinds, metadata.View{}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("bookkeeping write should not bust cache, got %d queries", calls.Load())
	}

	// 3. Relevant write advances LibraryTag, busting cache and returning updated counts.
	if err := s.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE slots SET state = 'wanted' WHERE id = ?`, slotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	got3, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base.Add(4*time.Minute), kinds, metadata.View{})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("relevant write should bust cache, got %d queries", calls.Load())
	}
	if got3["show"].Missing != 1 || got3["show"].Better != 0 {
		t.Fatalf("expected updated missing=1 better=0, got %+v", got3["show"])
	}

	// 8. Mutating the returned map must not corrupt the cached entry.
	got3["show"] = homeLibraryKind{Titles: 999}
	got4, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base.Add(5*time.Minute), kinds, metadata.View{})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || got4["show"].Titles != 1 {
		t.Fatalf("mutated caller map leaked into cache: calls=%d titles=%d", calls.Load(), got4["show"].Titles)
	}
}

// Writes outside the tables the counts read keep them, though they move
// HomeTag; a change to any table they read is counted at once.
func TestHomeLibraryCountsKeptAcrossOtherWrites(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	h := testHandlers(s, metadata.Lab())
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	insertCountsShow(t, s, "Show A", base.Add(-time.Hour), "wanted")
	var calls atomic.Int32
	countQueryHook(h, &calls, nil)
	kinds := []string{"movie", "show", "artist"}
	where, args := homeWhere(kinds, metadata.View{})
	counts := func() homeLibraryKind {
		t.Helper()
		got, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base, kinds, metadata.View{})
		if err != nil {
			t.Fatal(err)
		}
		return got["show"]
	}
	if got := counts(); got.Titles != 1 || got.Parts != 1 || got.Items != 1 || got.Missing != 1 {
		t.Fatalf("first counts: %+v", got)
	}
	for _, c := range []struct {
		name, sql string
		recount   bool
		want      homeLibraryKind
	}{
		{"another table", "UPDATE pick_rules SET updated_at = updated_at || 'x'", false, homeLibraryKind{Titles: 1, Parts: 1, Items: 1, Missing: 1}},
		{"an episode no longer kept up to date", "UPDATE items SET keep_up_to_date = 0", true, homeLibraryKind{Titles: 1, Parts: 1, Items: 1}},
		{"a season dropped", "UPDATE parts SET dropped_at = '2026-01-01T00:00:00Z'", true, homeLibraryKind{Titles: 1}},
		{"a title removed", "UPDATE titles SET state = 'removed'", true, homeLibraryKind{}},
	} {
		home, before := s.HomeTag(), calls.Load()
		if err := s.Write(t.Context(), func(tx *sql.Tx) error { _, err := tx.Exec(c.sql); return err }); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if s.HomeTag() == home {
			t.Fatalf("%s: the write changed no row", c.name)
		}
		if got := counts(); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
		if recount := calls.Load() != before; recount != c.recount {
			t.Errorf("%s: counted again = %v, want %v", c.name, recount, c.recount)
		}
	}
}

func TestHomeLibraryCountsCacheAirTimeAndLowerBound(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	h := testHandlers(s, metadata.Lab())
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	insertCountsShow(t, s, "Upcoming Show", base.Add(10*time.Minute), "wanted")

	var calls atomic.Int32
	countQueryHook(h, &calls, nil)

	kinds := []string{"movie", "show", "artist"}
	where, args := homeWhere(kinds, metadata.View{})

	// 4. Air-time boundary: T -> miss (0), T+5m -> hit (0), T+10m -> miss (1), T+15m -> hit (1).
	c0, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base, kinds, metadata.View{})
	if err != nil {
		t.Fatal(err)
	}
	c5, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base.Add(5*time.Minute), kinds, metadata.View{})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 || c0["show"].Missing != 0 || c5["show"].Missing != 0 {
		t.Fatalf("before air time: calls=%d c0=%+v c5=%+v", calls.Load(), c0["show"], c5["show"])
	}

	c10, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base.Add(10*time.Minute), kinds, metadata.View{})
	if err != nil {
		t.Fatal(err)
	}
	c15, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base.Add(15*time.Minute), kinds, metadata.View{})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || c10["show"].Missing != 1 || c15["show"].Missing != 1 {
		t.Fatalf("at/after air time: calls=%d c10=%+v c15=%+v", calls.Load(), c10["show"], c15["show"])
	}

	// 5. Lower bound: an older request (T+5m) must miss and must not overwrite T+10m.
	cOlder, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base.Add(5*time.Minute), kinds, metadata.View{})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 || cOlder["show"].Missing != 0 {
		t.Fatalf("older request: calls=%d cOlder=%+v", calls.Load(), cOlder["show"])
	}
	c12, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base.Add(12*time.Minute), kinds, metadata.View{})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 || c12["show"].Missing != 1 {
		t.Fatalf("older request overwrote newer cache: calls=%d c12=%+v", calls.Load(), c12["show"])
	}
}

func TestHomeLibraryCountsCacheWriteDuringReadAndKeyIsolation(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	h := testHandlers(s, metadata.Lab())
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	insertCountsShow(t, s, "Show B", base.Add(-time.Hour), "wanted")

	// 6. Relevant write landing during read must prevent caching the stale snapshot.
	var calls atomic.Int32
	var writeOnce sync.Once
	countQueryHook(h, &calls, func(ctx context.Context) {
		writeOnce.Do(func() {
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec(`UPDATE titles SET name = 'Show B Updated' WHERE name = 'Show B'`)
				return err
			}); err != nil {
				t.Error(err)
			}
		})
	})

	kinds := []string{"movie", "show", "artist"}
	where, args := homeWhere(kinds, metadata.View{})
	if _, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base, kinds, metadata.View{}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base.Add(time.Minute), kinds, metadata.View{}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("write during read should skip publishing to cache, got %d queries", calls.Load())
	}

	// 7. Key isolation across kinds, max rating, and hidden kinds (even when Max == "").
	views := []struct {
		kinds []string
		max   metadata.View
	}{
		{[]string{"movie", "show"}, metadata.View{}},
		{[]string{"movie", "show", "artist"}, metadata.View{Max: "TV-PG"}},
		{[]string{"movie", "show", "artist"}, metadata.View{Hidden: []string{"shows"}}},
	}
	for i, v := range views {
		w, a := homeWhere(v.kinds, v.max)
		if _, err := h.cachedHomeLibraryCounts(t.Context(), w, a, base.Add(2*time.Minute), v.kinds, v.max); err != nil {
			t.Fatal(err)
		}
		if got, want := calls.Load(), int32(3+i); got != want {
			t.Fatalf("view %d should miss cache: got %d queries, want %d", i, got, want)
		}
	}
}

func TestHomeAtReusesLibraryCountsAcrossMinuteRollover(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	h := testHandlers(s, metadata.Lab())
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	insertCountsShow(t, s, "HTTP Show", base.Add(-time.Hour), "wanted")

	var calls atomic.Int32
	countQueryHook(h, &calls, nil)

	for i := range 2 {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/home", nil)
		rec := httptest.NewRecorder()
		h.homeAt(rec, req, base.Add(time.Duration(i*2)*time.Minute))
		if rec.Code != http.StatusOK {
			t.Fatalf("call %d status %d", i, rec.Code)
		}
		var body struct {
			Library map[string]homeLibraryKind `json:"library"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Library["show"].Titles != 1 || body.Library["show"].Missing != 1 {
			t.Fatalf("call %d unexpected library counts: %+v", i, body.Library["show"])
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 library counts query across 2 homeAt calls, got %d", calls.Load())
	}
}

func TestHomeLibraryCountsCacheConcurrent(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	h := testHandlers(s, metadata.Lab())
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	insertCountsShow(t, s, "Concurrent Show", base.Add(-time.Hour), "wanted")

	kinds := []string{"movie", "show", "artist"}
	where, args := homeWhere(kinds, metadata.View{})

	var wg sync.WaitGroup
	for g := range 6 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 10 {
				if id == 0 && i%3 == 0 {
					_ = s.Write(t.Context(), func(tx *sql.Tx) error {
						_, err := tx.Exec(`UPDATE titles SET sort_name = name WHERE kind = 'show'`)
						return err
					})
				}
				got, err := h.cachedHomeLibraryCounts(t.Context(), where, args, base.Add(time.Duration(i)*time.Minute), kinds, metadata.View{})
				if err != nil {
					t.Error(err)
					return
				}
				if got["show"].Titles != 1 {
					t.Errorf("unexpected title count: %+v", got["show"])
					return
				}
			}
		}(g)
	}
	wg.Wait()
}
