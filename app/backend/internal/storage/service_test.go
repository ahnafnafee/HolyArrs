package storage

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func newService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := database.Open(dir, database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	art := filepath.Join(dir, "artwork")
	_ = os.MkdirAll(art, 0o700)
	return &Service{Store: st, Artwork: &library.ArtworkCache{Dir: art}}, dir
}

func fill(t *testing.T, s *Service, n int, at time.Time) {
	t.Helper()
	c := metadata.LookupCache{Store: s.Store}
	for i := 0; i < n; i++ {
		body := []byte(`{"v":"` + strings.Repeat(string(rune('a'+i%26))+"q"+string(rune('a'+(i*7)%26)), 400) + `"}`)
		if err := c.Put(context.Background(), "details|"+string(rune('A'+i%26))+strings.Repeat("k", i), body, at, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReportShowsEveryPartAndLimits(t *testing.T) {
	s, _ := newService(t)
	fill(t, s, 20, time.Now())
	r, err := s.Report(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]Part{}
	for _, p := range r.Parts {
		ids[p.ID] = p
	}
	for _, id := range []string{PartMetadata, PartExplore, PartArtwork, PartHistory, PartBackups, PartLibrary} {
		if _, ok := ids[id]; !ok {
			t.Fatalf("part %s missing", id)
		}
	}
	if ids[PartMetadata].Items != 20 || ids[PartMetadata].Bytes == 0 || len(ids[PartMetadata].Detail) == 0 {
		t.Fatalf("metadata part = %+v", ids[PartMetadata])
	}
	if r.MetadataMB != DefaultMetadataMB || r.ArtworkGB != 5 || ids[PartLibrary].Clearable || ids[PartBackups].Clearable {
		t.Fatalf("limits or clearable wrong: %+v", r)
	}
}

func TestClearPartsAndRefusals(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	fill(t, s, 5, time.Now())
	if _, err := s.Clear(ctx, PartLibrary, 0); err == nil {
		t.Fatal("the person's own data must not be clearable")
	}
	if _, err := s.Clear(ctx, "nonsense", 0); err == nil {
		t.Fatal("an unknown part must be refused")
	}
	if n, err := s.Clear(ctx, PartMetadata, 0); err != nil || n != 5 {
		t.Fatalf("clear metadata = %d, %v", n, err)
	}
}

func TestSetLimitsValidatesAndApplies(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	var got int64
	s.SetArtworkCap = func(n int64) { got = n }
	bad, ok := 3, 7
	if err := s.SetLimits(ctx, Limits{ArtworkGB: &bad}, database.System); err == nil {
		t.Fatal("3 GB is not a choice")
	}
	if err := s.SetLimits(ctx, Limits{MetadataMB: &ok}, database.System); err == nil {
		t.Fatal("7 MB is not a choice")
	}
	g, m, d := 10, 128, 7
	if err := s.SetLimits(ctx, Limits{ArtworkGB: &g, MetadataMB: &m, HistoryRoutine: &d}, database.System); err != nil {
		t.Fatal(err)
	}
	if got != 10<<30 || s.MetadataMB(ctx) != 128 || database.ReadHistoryKeep(ctx, s.Store.Read()).RoutineDays != 7 {
		t.Fatalf("not applied: cap=%d mb=%d", got, s.MetadataMB(ctx))
	}
}

func TestEnforceKeepsTheStoreUnderItsLimit(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	fill(t, s, 300, time.Now())
	before, _ := s.Report(ctx)
	mb := 0
	for _, c := range MetadataChoices {
		if c != 0 && (mb == 0 || c < mb) {
			mb = c
		}
	}
	// Larger than the smallest choice: shrink the limit to what half of it holds.
	half := before.Parts[0].Bytes / 2
	if _, err := metadata.LookupCache(metadata.LookupCache{Store: s.Store}).CapTo(ctx, half); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Report(ctx)
	if after.Parts[0].Bytes > half {
		t.Fatalf("over the limit: %d > %d", after.Parts[0].Bytes, half)
	}
	if _, _, err := s.Enforce(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestCompactGivesSpaceBack(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	fill(t, s, 400, time.Now())
	before, _ := s.Store.FileBytes()
	if _, err := s.Clear(ctx, PartMetadata, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.Compact(ctx); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Store.FileBytes()
	if after >= before {
		t.Fatalf("database file did not shrink: %d -> %d", before, after)
	}
}

func TestRoutes(t *testing.T) {
	s, _ := newService(t)
	mux := http.NewServeMux()
	s.Routes(mux)
	do := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewBufferString(body)))
		return rec
	}
	if rec := do("GET", "/api/v1/storage", ""); rec.Code != 200 || !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("GET = %d %s", rec.Code, rec.Body)
	}
	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/api/v1/storage/clear", `{"part":"library"}`, 400},
		{"POST", "/api/v1/storage/clear", `{"part":"metadata","days":-1}`, 400},
		{"POST", "/api/v1/storage/clear", `not json`, 400},
		{"POST", "/api/v1/storage/clear", `{"part":"metadata","days":3}`, 200},
		{"PUT", "/api/v1/storage/limits", `{"artwork_gb":3}`, 400},
		{"PUT", "/api/v1/storage/limits", `{"artwork_gb":2}`, 200},
		{"POST", "/api/v1/storage/compact", ``, 200},
	} {
		if rec := do(c.method, c.path, c.body); rec.Code != c.want {
			t.Errorf("%s %s %s = %d, want %d (%s)", c.method, c.path, c.body, rec.Code, c.want, rec.Body)
		}
	}
}

func TestEnforceShrinksTheFileWhenMuchIsFree(t *testing.T) {
	old := autoShrinkMin
	autoShrinkMin = 1 << 20
	t.Cleanup(func() { autoShrinkMin = old })
	s, _ := newService(t)
	ctx := context.Background()
	fill(t, s, 600, time.Now())
	if err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		// Plain rows like those stored before packing existed.
		_, err := tx.Exec("UPDATE lookup_cache SET body = body || zeroblob(20000)")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	before, _ := s.Store.FileBytes()
	if _, err := s.Clear(ctx, PartMetadata, 0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Enforce(ctx); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Store.FileBytes()
	if after >= before/2 {
		t.Fatalf("the daily pass left the database at %d of %d bytes", after, before)
	}
}
