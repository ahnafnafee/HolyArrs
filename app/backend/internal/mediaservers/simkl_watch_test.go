package mediaservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// fakeSimklPeople plays Simkl for two people: sim-1 completed The Matrix,
// sim-2 watched Severance 1x1. It counts the all-items reads.
type fakeSimklPeople struct {
	mu    sync.Mutex
	n     int
	reads int
	stamp string
}

func (f *fakeSimklPeople) serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/oauth2/device":
			_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "dev", "user_code": "C", "verification_uri": "https://simkl.com/pin", "expires_in": 900, "interval": 1})
			return
		case "/oauth2/token":
			f.n++
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "sim-" + string(rune('0'+f.n)), "refresh_token": "r", "expires_in": 7 * 86400})
			return
		}
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch {
		case r.URL.Path == "/sync/activities":
			_, _ = w.Write([]byte(`{"all":"` + f.stamp + `","movies":{"all":"` + f.stamp + `"}}`))
			return
		case strings.HasPrefix(r.URL.Path, "/sync/all-items/"):
			f.reads++
		}
		switch {
		case r.URL.Path == "/sync/all-items/movies/completed" && tok == "sim-1":
			_, _ = w.Write([]byte(`{"movies":[{"last_watched_at":"2026-11-01T20:00:00Z","movie":{"ids":{"tmdb":603}}}]}`))
		case r.URL.Path == "/sync/all-items/shows" && tok == "sim-2":
			_, _ = w.Write([]byte(`{"shows":[{"show":{"ids":{"tvdb":100}},"seasons":[{"number":1,"episodes":[{"number":1,"watched_at":"2026-11-02T20:00:00Z"},{"number":2}]}]}]}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestSimklWatchedPerPerson: each person's Simkl watched marks
// (completed movies, watched episodes) are read with their own sign-in into
// their own rows, show only in that person's Watched marks, and never in
// Watched by anyone or Who watched what. Unchanged activities ask Simkl for
// nothing more; turning the switch off drops that person's rows.
func TestSimklWatchedPerPerson(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	movie, show := watchTitles(t, w)
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES
			(1, 't', '{}', 't', '{}', 'Luis', 'owner', 'x'), (2, 't', '{}', 't', '{}', 'Ana', 'member', 'x')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f := &fakeSimklPeople{stamp: "2026-12-01T00:00:00Z"}
	auth := &metadata.SimklAuth{Secrets: w.v, Base: f.serve(t).URL}
	if err := w.v.SetSetting(ctx, metadata.SimklKeyGroup, metadata.SimklKeyName, "sid", database.System); err != nil {
		t.Fatal(err)
	}
	for _, p := range []int64{1, 2} {
		if _, err := auth.StartSignIn(ctx, p, database.Actor{Kind: "user", ID: p}); err != nil {
			t.Fatal(err)
		}
		if s, err := auth.CheckSignIn(ctx, p); s != metadata.TraktSignedIn || err != nil {
			t.Fatalf("sign-in of %d: %q %v", p, s, err)
		}
		if err := auth.SetOn(ctx, p, true); err != nil {
			t.Fatal(err)
		}
	}
	watchOn(t, w, true)
	l := &Linker{Store: w.s, Vault: w.v, Simkl: auth}
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	owner, ana := mine(t, w, 1), mine(t, w, 2)
	if !slices.Equal(owner.Movies, []int64{movie}) || len(owner.Shows) != 0 {
		t.Fatalf("owner's marks %+v", owner)
	}
	if len(ana.Movies) != 0 || ana.Shows[show][1] != 1 || len(ana.Shows[show]) != 1 {
		t.Fatalf("Ana's marks %+v (an episode with no watched date is not watched)", ana)
	}
	anyone, err := WatchedByAnyone(ctx, w.s.Read())
	if err != nil || len(anyone.Titles) != 0 {
		t.Fatalf("watched by anyone %+v %v: Simkl rows are each person's own", anyone, err)
	}
	reads := f.reads
	if err := l.ReadWatchHistory(ctx); err != nil || f.reads != reads {
		t.Fatalf("unchanged activities read again: %v, %d -> %d", err, reads, f.reads)
	}
	if err := auth.SetOn(ctx, 2, false); err != nil {
		t.Fatal(err)
	}
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	if got := mine(t, w, 2); len(got.Shows) != 0 {
		t.Fatalf("switch off kept Ana's rows: %+v", got)
	}
	if got := mine(t, w, 1); len(got.Movies) != 1 {
		t.Fatalf("Ana's switch dropped the owner's rows: %+v", got)
	}
	// Turned back on, the marks come back though Simkl did not change.
	if err := auth.SetOn(ctx, 2, true); err != nil {
		t.Fatal(err)
	}
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	if got := mine(t, w, 2); got.Shows[show][1] != 1 {
		t.Fatalf("switched back on, Ana's marks stay missing: %+v", got)
	}
	// Watch history off drops every row; on again, they come back.
	watchOn(t, w, false)
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	watchOn(t, w, true)
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	if got := mine(t, w, 1); len(got.Movies) != 1 {
		t.Fatalf("watch history back on, the owner's marks stay missing: %+v", got)
	}
}
