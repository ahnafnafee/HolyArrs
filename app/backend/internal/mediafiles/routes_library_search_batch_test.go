package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestLibrarySearchBatchesOnlyVisiblePickedTitles(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	now := database.FormatTime(time.Now().UTC())
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		for i := 1; i <= 30; i++ {
			kind := "movie"
			if i%2 == 0 {
				kind = "show"
			}
			if _, err := tx.Exec(`INSERT INTO titles (kind, name, sort_name, year, state, metadata_source, why_added, new_parts_policy, pack_window, status, source_ids, aliases, genres, people, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, ?, 2020, 'active', 'tmdb', 'by_hand', 'all', 0, 'released', '{}', '[]', '[]', '[]', ?, '{"kind":"system"}', ?, '{"kind":"system"}')`,
				kind, fmt.Sprintf("The Movie %02d", i), fmt.Sprintf("the movie %02d", i), now, now); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	var batchCalls int
	var batched []Title
	var viewCalls int
	type batchMarkerKey struct{}

	h := &Handlers{Deps: Deps{Store: s, KidMax: func(*http.Request) metadata.View { return metadata.View{} }}}
	h.TitleBatch = func(ctx context.Context, ts []Title) (context.Context, error) {
		batchCalls++
		batched = append([]Title(nil), ts...)
		return context.WithValue(ctx, batchMarkerKey{}, true), nil
	}
	h.TitleView = func(ctx context.Context, ti Title) (any, error) {
		if ok, _ := ctx.Value(batchMarkerKey{}).(bool); !ok {
			t.Fatalf("TitleView called without batched context for title %d", ti.ID)
		}
		viewCalls++
		return map[string]any{"id": ti.ID, "kind": ti.Kind}, nil
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/library/search?q=the&kind=movie", nil)
	rec := httptest.NewRecorder()
	h.librarySearch(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if batchCalls != 1 {
		t.Fatalf("TitleBatch called %d times, want 1", batchCalls)
	}
	if len(batched) != 15 {
		t.Fatalf("batched %d titles, want 15 movies", len(batched))
	}
	for _, ti := range batched {
		if ti.Kind != "movie" {
			t.Fatalf("batched non-movie title: %+v", ti)
		}
	}
	if viewCalls != 15 {
		t.Fatalf("TitleView called %d times, want 15", viewCalls)
	}

	// Verify capping at librarySearchMax (24) when kind=all matches 30 titles.
	batchCalls, batched, viewCalls = 0, nil, 0
	req = httptest.NewRequest(http.MethodGet, "/api/v1/library/search?q=the&kind=all", nil)
	rec = httptest.NewRecorder()
	h.librarySearch(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if batchCalls != 1 || len(batched) != librarySearchMax || viewCalls != librarySearchMax {
		t.Fatalf("all-kind search: batchCalls=%d batched=%d viewCalls=%d, want 1/%d/%d", batchCalls, len(batched), viewCalls, librarySearchMax, librarySearchMax)
	}
	var body struct {
		Titles []any `json:"titles"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Titles) != librarySearchMax {
		t.Fatalf("response titles=%d err=%v, want %d", len(body.Titles), err, librarySearchMax)
	}
}
