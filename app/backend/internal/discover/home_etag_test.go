package discover

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestHomePreQueryETagShortCircuitsAndInvalidatesOnWrite(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	kidMax := metadata.View{}
	h := &Handlers{
		Store:  s,
		UserID: func(*http.Request) int64 { return 1 },
		KidMax: func(*http.Request) metadata.View { return kidMax },
		PartOn: func(parts.Part) bool { return true },
	}

	// 1. Initial GET -> 200 with ETag.
	rec1 := httptest.NewRecorder()
	rec1.Header().Add("Vary", "Accept-Encoding")
	h.home(rec1, httptest.NewRequest(http.MethodGet, "/api/v1/home", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("first GET status %d", rec1.Code)
	}
	vary := strings.Join(rec1.Header().Values("Vary"), ",")
	for _, input := range []string{"Accept-Encoding", "Cookie", "Authorization", "X-Api-Key", "X-Holyarrs-For-User", "X-HolyArrs-Language", "Accept-Language"} {
		if !strings.Contains(vary, input) {
			t.Fatalf("Vary %q missing %s", vary, input)
		}
	}
	tag1 := rec1.Header().Get("ETag")
	if tag1 == "" {
		t.Fatal("missing ETag header")
	}

	// 2. Repeat GET with If-None-Match -> 304 with empty body.
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/home", nil)
	req2.Header.Set("If-None-Match", tag1)
	rec2 := httptest.NewRecorder()
	h.home(rec2, req2)
	if rec2.Code != http.StatusNotModified || rec2.Body.Len() != 0 {
		t.Fatalf("repeat GET: status=%d body=%d, want 304 empty", rec2.Code, rec2.Body.Len())
	}

	// 3. After a write that changes Home, the same If-None-Match gets 200 with a new ETag.
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "titles", &mediafiles.Title{Kind: "movie", Name: "New", SortName: "new", MetadataSource: "tmdb", WhyAdded: "by_hand", State: "active", NewPartsPolicy: "all", ReleaseGate: "released", GateDriver: "none", Status: "released"}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/home", nil)
	req3.Header.Set("If-None-Match", tag1)
	rec3 := httptest.NewRecorder()
	h.home(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("post-write GET status %d, want 200", rec3.Code)
	}
	tag3 := rec3.Header().Get("ETag")
	if tag3 == "" || tag3 == tag1 {
		t.Fatalf("post-write ETag did not change: old=%q new=%q", tag1, tag3)
	}

	// 4. Different viewer (Kid) must not match Owner's ETag.
	kidMax = metadata.View{Max: "PG"}
	req4 := httptest.NewRequest(http.MethodGet, "/api/v1/home", nil)
	req4.Header.Set("If-None-Match", tag3)
	rec4 := httptest.NewRecorder()
	h.home(rec4, req4)
	if rec4.Code != http.StatusOK || rec4.Header().Get("ETag") == tag3 {
		t.Fatalf("kid viewer matched owner ETag: status=%d tag=%q", rec4.Code, rec4.Header().Get("ETag"))
	}
}

func TestHomeRevalidationAfterJobWriteNeedsNoReader(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	h := testHandlers(s, metadata.Lab())
	h.UserID = func(*http.Request) int64 { return 7 }
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	request := func(ctx context.Context, tag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/home", nil).WithContext(webserver.ContextWith(ctx, webserver.Caller{UserID: 7, Role: webserver.RoleMember}))
		req.Header.Set("If-None-Match", tag)
		rec := httptest.NewRecorder()
		h.homeAt(rec, req, now)
		return rec
	}
	err = s.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO users (id, name, role, state, created_at, updated_at, created_by, updated_by, password_hash)
			VALUES (7, 'member', 'member', 'active', 't', 't', '"system"', '"system"', '')`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	first := request(t.Context(), "")
	tag := first.Header().Get("ETag")
	if first.Code != 200 || tag == "" {
		t.Fatalf("first response: %d %s", first.Code, first.Body)
	}
	queue := jobs.New(s, jobs.Options{})
	_, _, err = queue.Enqueue(t.Context(), "refresh_titles", nil, nil, "", database.System)
	if err != nil {
		t.Fatal(err)
	}
	s.Read().SetMaxOpenConns(1)
	held, err := s.Read().Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	waits := s.Read().Stats().WaitCount
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	again := request(ctx, tag)
	if again.Code != 304 || again.Body.Len() != 0 || s.Read().Stats().WaitCount != waits {
		t.Fatalf("conditional Home after queue write: status %d, body %s, reader waits %d", again.Code, again.Body, s.Read().Stats().WaitCount-waits)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE users SET personal_view=1 WHERE id=7")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	personal := request(t.Context(), tag)
	if personal.Code != 200 || !strings.Contains(personal.Body.String(), `"personal":true`) {
		t.Fatalf("after switching personal view: %d %s", personal.Code, personal.Body)
	}
}

func TestHomeRevalidationExpiryAndVisibility(t *testing.T) {
	s := homeStore(t)
	h := testHandlers(s, metadata.Lab())
	now := time.Date(2026, 1, 2, 23, 59, 58, 0, time.UTC)
	day := now.Truncate(24 * time.Hour)
	err := s.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "titles", &mediafiles.Title{Kind: "movie", Name: "Tonight", SortName: "tonight", MetadataSource: "tmdb", SourceIDs: map[string]string{"tmdb": "1234"}, WhyAdded: "by_hand", State: "active", NewPartsPolicy: "all", ReleaseGate: "released", GateDriver: "none", Status: "announced", DigitalDate: &day}, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	get := func(at time.Time, language, tag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/home", nil)
		req.Header.Set("X-HolyArrs-Language", language)
		req.Header.Set("If-None-Match", tag)
		rec := httptest.NewRecorder()
		h.homeAt(rec, req, at)
		return rec
	}
	first := get(now, "en", "")
	if first.Code != 200 || !strings.Contains(first.Body.String(), "Tonight") {
		t.Fatalf("first Home: %d %s", first.Code, first.Body)
	}
	tag := first.Header().Get("ETag")

	// Sorting keys aren't displayed by Home; a new generation can still have identical bytes.
	err = s.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET sort_name='another sort'")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	same := get(now, "en", tag)
	if same.Code != 304 || same.Body.Len() != 0 || same.Header().Get("ETag") != tag {
		t.Fatalf("identical Home: %d %s", same.Code, same.Body)
	}
	tomorrow := get(now.Add(3*time.Second), "en", tag)
	if tomorrow.Code != 200 || strings.Contains(tomorrow.Body.String(), "Tonight") {
		t.Fatalf("next day's Home: %d %s", tomorrow.Code, tomorrow.Body)
	}

	// A translated name may arrive in the provider cache without a database commit.
	// Other languages keep the early 304 and show it at the next minute.
	early := now.Add(-90 * time.Second)
	original := get(early, "es", "")
	if original.Code != 200 || !strings.Contains(original.Body.String(), "Tonight") {
		t.Fatalf("initial translation fallback: %d %s", original.Code, original.Body)
	}
	if again := get(early, "es", original.Header().Get("ETag")); again.Code != 304 {
		t.Fatalf("unchanged translated Home: %d", again.Code)
	}
	h.Metadata = spanishText{metadata.Lab()}
	translated := get(now, "es", original.Header().Get("ETag"))
	if translated.Code != 200 || !strings.Contains(translated.Body.String(), "Título 1234") {
		t.Fatalf("updated translation: %d %s", translated.Code, translated.Body)
	}

	h.KidMax = func(*http.Request) metadata.View { return metadata.View{Hidden: []string{"movies"}} }
	hidden := get(now, "en", tag)
	if hidden.Code != 200 || strings.Contains(hidden.Body.String(), "Tonight") {
		t.Fatalf("hidden movies: %d %s", hidden.Code, hidden.Body)
	}
}

func TestHomeRevalidationDuringRelevantCommit(t *testing.T) {
	s := homeStore(t)
	s.Read().SetMaxOpenConns(1)
	h := testHandlers(s, metadata.Lab())
	now := time.Now()
	// Hold the reader until the handler selects its revision and tries its first
	// query. On the follow-up read this also proves that it rebuilds the page.
	blockedRead := func(tag string) (func(), <-chan *httptest.ResponseRecorder) {
		t.Helper()
		conn, err := s.Read().Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		release := func() { _ = conn.Close() }
		waits := s.Read().Stats().WaitCount
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/home", nil)
			req.Header.Set("If-None-Match", tag)
			rec := httptest.NewRecorder()
			h.homeAt(rec, req, now)
			done <- rec
		}()
		deadline := time.Now().Add(5 * time.Second)
		for s.Read().Stats().WaitCount == waits {
			select {
			case rec := <-done:
				t.Fatalf("Home reused a validator from a racing build: %d", rec.Code)
			default:
			}
			if time.Now().After(deadline) {
				t.Fatal("Home did not request the reader")
			}
			time.Sleep(time.Millisecond)
		}
		return release, done
	}
	release, first := blockedRead("")
	if err := s.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "titles", &mediafiles.Title{Kind: "movie", Name: "A movie", SortName: "movie", MetadataSource: "tmdb", WhyAdded: "by_hand", State: "active", NewPartsPolicy: "all", ReleaseGate: "released", GateDriver: "none", Status: "released"}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	release()
	reply := <-first
	if reply.Code != 200 || reply.Header().Get("ETag") == "" {
		t.Fatalf("initial Home: %d %s", reply.Code, reply.Body)
	}
	release, second := blockedRead(reply.Header().Get("ETag"))
	release()
	if r := <-second; r.Code != 304 || r.Body.Len() != 0 {
		t.Fatalf("revalidation after racing write: %d %s", r.Code, r.Body)
	}
}
