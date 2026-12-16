package mediaservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// fakeTraktPeople plays Trakt for several people: each device sign-in gets
// its own token (tok-1, tok-2, ...). tok-1 watched The Matrix, tok-2
// watched Severance 1x1. A token in refuse is refused.
type fakeTraktPeople struct {
	mu     sync.Mutex
	n      int
	refuse map[string]bool
}

func (f *fakeTraktPeople) serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/oauth/device/code":
			_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "dev", "user_code": "CODE", "verification_url": "https://trakt.tv/activate", "expires_in": 600, "interval": 1})
			return
		case "/oauth/device/token":
			f.n++
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok-" + string(rune('0'+f.n)), "refresh_token": "ref", "expires_in": 86400})
			return
		}
		tok := r.Header.Get("Authorization")
		if f.refuse[tok[len("Bearer "):]] {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/users/settings":
			_, _ = w.Write([]byte(`{"user":{"username":"` + tok[len("Bearer "):] + `"}}`))
		case r.URL.Path == "/sync/watched/movies" && tok == "Bearer tok-1":
			_, _ = w.Write([]byte(`[{"plays":1,"movie":{"ids":{"tmdb":603}}}]`))
		case r.URL.Path == "/sync/watched/shows" && tok == "Bearer tok-2":
			_, _ = w.Write([]byte(`[{"plays":1,"show":{"ids":{"tvdb":100}},"seasons":[{"number":1,"episodes":[{"number":1,"plays":1}]}]}]`))
		default:
			_, _ = w.Write([]byte(`[]`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// traktPeopleWorld has the owner (1) and Ana (2), both signed in with
// Trakt, the owner first, with "Bring in what I watch elsewhere" on.
func traktPeopleWorld(t *testing.T, f *fakeTraktPeople) (*world, *Linker, *metadata.TraktAuth, int64, int64) {
	t.Helper()
	w := newWorld(t)
	ctx := context.Background()
	movie, show := watchTitles(t, w)
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES
			(1, 't', '{}', 't', '{}', 'Luis', 'owner', 'x'), (2, 't', '{}', 't', '{}', 'Ana', 'member', 'x')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	auth := &metadata.TraktAuth{Secrets: w.v, Base: f.serve(t).URL}
	if err := w.v.SetSetting(ctx, metadata.TraktKeyGroup, metadata.TraktKeyName, "cid", database.System); err != nil {
		t.Fatal(err)
	}
	for _, p := range []int64{1, 2} {
		if _, err := auth.StartSignIn(ctx, p, database.Actor{Kind: "user", ID: p}); err != nil {
			t.Fatal(err)
		}
		if s, err := auth.CheckSignIn(ctx, p, true); s != metadata.TraktSignedIn || err != nil {
			t.Fatalf("sign-in of %d: %q %v", p, s, err)
		}
	}
	watchOn(t, w, true)
	return w, &Linker{Store: w.s, Vault: w.v, Trakt: auth}, auth, movie, show
}

// TestTraktWatchedPerPerson: each person's Trakt history is read
// with their own sign-in into their own rows only. A member's Trakt rows
// show in their own Watched marks, never in Watched by anyone or Who
// watched what; the owner's show there as before.
func TestTraktWatchedPerPerson(t *testing.T) {
	ctx := context.Background()
	f := &fakeTraktPeople{refuse: map[string]bool{}}
	w, l, _, movie, show := traktPeopleWorld(t, f)
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	owner, ana := mine(t, w, 1), mine(t, w, 2)
	if !slices.Equal(owner.Movies, []int64{movie}) || len(owner.Shows) != 0 {
		t.Fatalf("owner's marks %+v", owner)
	}
	if len(ana.Movies) != 0 || ana.Shows[show][1] != 1 {
		t.Fatalf("Ana's marks %+v", ana)
	}
	anyone, err := WatchedByAnyone(ctx, w.s.Read())
	if err != nil || !slices.Equal(anyone.Titles, []int64{movie}) {
		t.Fatalf("watched by anyone %+v %v: only the owner's Trakt rows count", anyone, err)
	}
	sum, err := Watched(ctx, w.s.Read())
	if err != nil || len(sum.People) != 1 || *sum.People[0].UserID != 1 {
		t.Fatalf("who watched what %+v %v", sum, err)
	}
	// One person replaces only their own rows.
	if err := replaceTraktWatchState(ctx, w.s, 2, "tok-2", nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := mine(t, w, 1); len(got.Movies) != 1 {
		t.Fatalf("Ana's replace touched the owner's rows: %+v", got)
	}
}

// TestTraktOnePersonFails: Trakt refusing one person's token ends
// only their sign-in and drops only their rows; the others' rows stay.
func TestTraktOnePersonFails(t *testing.T) {
	ctx := context.Background()
	f := &fakeTraktPeople{refuse: map[string]bool{}}
	w, l, auth, movie, _ := traktPeopleWorld(t, f)
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.refuse["tok-2"] = true
	f.mu.Unlock()
	if err := l.ReadWatchHistory(ctx); err == nil {
		t.Fatal("Ana's refused token was no error")
	}
	if auth.SignedIn(ctx, 2) || !auth.SignedIn(ctx, 1) {
		t.Fatal("the refusal ended the wrong sign-in")
	}
	if got := mine(t, w, 2); len(got.Shows) != 0 {
		t.Fatalf("Ana's rows kept: %+v", got)
	}
	if got := mine(t, w, 1); !slices.Equal(got.Movies, []int64{movie}) {
		t.Fatalf("owner's rows lost: %+v", got)
	}
}

// TestTraktSwitchOffDropsRows: turning "Bring in what I watch
// elsewhere" off drops that person's rows at the next read only; turning
// watch history off clears everyone's.
func TestTraktSwitchOffDropsRows(t *testing.T) {
	ctx := context.Background()
	f := &fakeTraktPeople{refuse: map[string]bool{}}
	w, l, auth, _, _ := traktPeopleWorld(t, f)
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	if err := auth.SetOn(ctx, 2, false); err != nil {
		t.Fatal(err)
	}
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	if got := mine(t, w, 2); len(got.Shows) != 0 {
		t.Fatalf("Ana's rows kept after she turned it off: %+v", got)
	}
	if got := mine(t, w, 1); len(got.Movies) != 1 {
		t.Fatalf("owner's rows lost: %+v", got)
	}
	watchOn(t, w, false)
	var n int
	if err := w.s.Read().QueryRow("SELECT count(*) FROM trakt_watch_state").Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows after watch history off: %d %v", n, err)
	}
}
