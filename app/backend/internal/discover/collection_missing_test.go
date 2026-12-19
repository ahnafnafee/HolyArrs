package discover

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// TestCollectionMissing: a series' missing movies are the released ones the
// Library lacks; owned, Never-add and unreleased movies are not offered, and
// an unreleased one is only counted (#1203).
func TestCollectionMissing(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	lf, err := library.AddFolder(ctx, s, library.FolderInput{Path: t.TempDir(), Kind: "movie", Label: "Movies"}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddMovie(ctx, s, metadata.Movie{Name: "Owned", Year: 2001, IDs: map[string]string{"tmdb": "11"}, Runtime: 100}, library.AddOptions{LibraryFolderID: lf.ID}, nil, now, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO never_add(kind, name, source_ids, created_at, created_by, updated_at, updated_by)
			VALUES('movie', 'Never', '{"tmdb":"13"}', ?1, '{"kind":"system"}', ?1, '{"kind":"system"}')`, now.Format(time.RFC3339))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	h := testHandlers(s, &metadata.Static{})
	h.CardFresh = func(context.Context, metadata.DiscoverItem, int64) (*engine.Fresh, error) { return nil, nil }
	items := []engine.Item{
		{TMDBID: "11", Kind: "movie", Name: "Owned", Released: "2001-12-19"},
		{TMDBID: "12", Kind: "movie", Name: "Missing", Year: 2002, Poster: "/p.jpg", Released: "2002-12-18"},
		{TMDBID: "13", Kind: "movie", Name: "Never", Released: "2003-12-17"},
		{TMDBID: "14", Kind: "movie", Name: "Soon", Released: "2027-05-01"},
		{TMDBID: "15", Kind: "movie", Name: "No date"},
	}
	got, err := h.missingFrom(ctx, metadata.View{}, 1, "119", items, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Parts) != 1 || got.Parts[0].TMDBID != "12" || got.Parts[0].Poster != "/p.jpg" || got.Coming != 2 {
		b, _ := json.Marshal(got)
		t.Fatalf("missing = %s", b)
	}

	// The route: bad ids are refused; a good one answers per series.
	m := http.NewServeMux()
	m.HandleFunc("GET /api/v1/collections/missing", h.collectionMissing)
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	for _, q := range []string{"", "ids=abc", "ids=-1"} {
		resp, err := http.Get(srv.URL + "/api/v1/collections/missing?" + q)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%q: status %d", q, resp.StatusCode)
		}
	}
	resp, err := http.Get(srv.URL + "/api/v1/collections/missing?ids=119,119")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct {
		Collections []CollectionMissing `json:"collections"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || resp.StatusCode != http.StatusOK || len(body.Collections) != 1 || body.Collections[0].TMDBID != "119" {
		t.Fatalf("route: %d %+v %v", resp.StatusCode, body, err)
	}
}

// Show missing counts toward the person's Explore asks a minute, like the
// other Explore reads; another person is not held back by it.
func TestCollectionMissingCounted(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	h := testHandlers(s, &metadata.Static{})
	now := time.Now()
	for range PerMinute {
		h.Cache.Allow(1, now)
	}
	rec := httptest.NewRecorder()
	h.collectionMissing(rec, httptest.NewRequest("GET", "/api/v1/collections/missing?ids=119", nil))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("over the limit: %d %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	// A filtered search asks the same lists: over the limit it says so and
	// asks nothing outside, for a grown-up as for a Kid.
	q := WithFilters(ParsePlainWords(""), url.Values{"genres": {"Action"}, "year_from": {"1990"}})
	if !q.Filtered() || q.Name != "" {
		t.Fatalf("filters not read: %+v", q)
	}
	more, note := h.plainMore(context.Background(), httptest.NewRequest("GET", "/api/v1/search", nil), q)
	if len(more) != 0 || note == "" {
		t.Fatalf("filtered search over the limit: %d titles, note %q", len(more), note)
	}
	// Someone else still gets through.
	h.UserID = func(*http.Request) int64 { return 2 }
	rec = httptest.NewRecorder()
	h.collectionMissing(rec, httptest.NewRequest("GET", "/api/v1/collections/missing?ids=119", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("other person: %d", rec.Code)
	}
}
