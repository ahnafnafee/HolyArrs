package mediaservers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// siloProfilesServer plays a Silo whose plays carry the profile that made
// them. profiles answers an account's profile list; a missing account gets
// a 404, as a Silo without the profile list would.
func siloProfilesServer(t *testing.T, profiles map[string]string, plays ...string) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	page := func(items ...string) string {
		return `{"items":[` + strings.Join(items, ",") + `],"page":{"has_more":false}}`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+tok || r.Method != http.MethodGet {
			rw.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		seen = append(seen, r.URL.Path)
		mu.Unlock()
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/api/v2/admin/catalog/items" && q.Get("type") == "movie":
			_, _ = rw.Write([]byte(page(`{"content_id":"movie-tmdb-603","type":"movie","tmdb_id":"603"}`)))
		case r.URL.Path == "/api/v2/admin/catalog/items" && q.Get("type") == "series":
			_, _ = rw.Write([]byte(page(`{"content_id":"series-s1","type":"series","tvdb_id":"100"}`)))
		case r.URL.Path == "/api/v2/admin/catalog/items" && q.Get("type") == "episode":
			_, _ = rw.Write([]byte(page(`{"content_id":"e-1","type":"episode","series_id":"series-s1"}`)))
		case r.URL.Path == "/api/v2/admin/playback-history":
			_, _ = rw.Write([]byte(page(plays...)))
		case strings.HasPrefix(r.URL.Path, "/api/v2/admin/users/") && strings.HasSuffix(r.URL.Path, "/profiles"):
			list, ok := profiles[strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v2/admin/users/"), "/profiles")]
			if !ok {
				rw.WriteHeader(http.StatusNotFound)
				return
			}
			if list == "fail" {
				rw.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = rw.Write([]byte(`{"items":[` + list + `],"page":{"has_more":false}}`))
		default:
			rw.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(seen) }
}

// siloProfilePlay is one finished play by a profile of an account.
func siloProfilePlay(user, name, profile, profileName, item, typ, season, episode string) string {
	return `{"user_id":"` + user + `","username":"` + name + `","profile_id":"` + profile + `","profile_name":"` + profileName +
		`","media_item_id":"` + item + `","media_type":"` + typ + `","ended_at":"2025-01-02T03:04:05.000Z","completed":true,` +
		`"season_number":` + season + `,"episode_number":` + episode + `}`
}

func readSiloWatch(t *testing.T, w *world, url string) {
	t.Helper()
	ctx := context.Background()
	if _, err := Add(ctx, w.s, w.v, Input{Name: "Silo", Kind: "silo", URL: url, Token: tok}, domain.System); err != nil {
		t.Fatal(err)
	}
	watchOn(t, w, true)
	if err := (&Linker{Store: w.s, Vault: w.v}).ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
}

// Each Silo profile is its own watch account, so a clean-up rule can pick
// one person on a shared account. The account's main profile keeps the
// account's own key and name, so history, links and rules made before stay
// as they are; another profile is keyed <account>:<profile> and named after
// the profile as Silo names it now. Each account's profiles are read once.
func TestSiloWatchHistoryProfiles(t *testing.T) {
	w := newWorld(t)
	watchTitles(t, w)
	srv, seen := siloProfilesServer(t, map[string]string{
		"1": `{"id":"p-john","name":"John","is_primary":true},{"id":"p-becky","name":"Becky","is_primary":false}`,
		"2": `{"id":"p-ron","name":"Ron","is_primary":true}`,
	},
		siloProfilePlay("1", "john", "p-john", "John", "movie-tmdb-603", "movie", "null", "null"),
		siloProfilePlay("1", "john", "p-becky", "Bec", "e-1", "episode", "1", "1"),
		siloProfilePlay("1", "john", "p-becky", "Bec", "movie-tmdb-603", "movie", "null", "null"),
		siloProfilePlay("2", "ron", "p-ron", "Ron", "e-1", "episode", "1", "1"),
	)
	readSiloWatch(t, w, srv.URL)
	want := []string{"1/john/movie/0x0/1", "1:p-becky/Becky/episode/1x1/1", "1:p-becky/Becky/movie/0x0/1", "2/ron/episode/1x1/1"}
	if got := watchRows(t, w); !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	calls := map[string]int{}
	for _, c := range seen() {
		if strings.HasSuffix(c, "/profiles") {
			calls[c]++
		}
	}
	if len(calls) != 2 || calls["/api/v2/admin/users/1/profiles"] != 1 || calls["/api/v2/admin/users/2/profiles"] != 1 {
		t.Fatalf("profile lists read %v", calls)
	}
}

// Without a profile list for an account (an older Silo), or without a
// profile on a play, plays stay with the account as before. A profile that
// is gone from the list keeps its own key, named as the play recorded it.
func TestSiloWatchHistoryProfilesFallback(t *testing.T) {
	w := newWorld(t)
	watchTitles(t, w)
	srv, _ := siloProfilesServer(t, map[string]string{
		"2": `{"id":"p-ron","name":"Ron","is_primary":true}`,
	},
		siloProfilePlay("1", "john", "p-john", "John", "movie-tmdb-603", "movie", "null", "null"),
		siloProfilePlay("1", "john", "p-becky", "Becky", "e-1", "episode", "1", "1"),
		siloProfilePlay("2", "ron", "", "", "movie-tmdb-603", "movie", "null", "null"),
		siloProfilePlay("2", "ron", "p-old", "Kid", "e-1", "episode", "1", "1"),
	)
	readSiloWatch(t, w, srv.URL)
	want := []string{"1/john/episode/1x1/1", "1/john/movie/0x0/1", "2/ron/movie/0x0/1", "2:p-old/Kid/episode/1x1/1"}
	if got := watchRows(t, w); !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
}

// A profile list that fails for another reason ends the pass, so the rows of
// the last whole pass stay: a passing error never folds a profile's plays
// back into the account.
func TestSiloWatchHistoryProfilesError(t *testing.T) {
	w := newWorld(t)
	watchTitles(t, w)
	srv, _ := siloProfilesServer(t, map[string]string{"1": "fail"},
		siloProfilePlay("1", "john", "p-becky", "Becky", "movie-tmdb-603", "movie", "null", "null"),
	)
	ctx := context.Background()
	if _, err := Add(ctx, w.s, w.v, Input{Name: "Silo", Kind: "silo", URL: srv.URL, Token: tok}, domain.System); err != nil {
		t.Fatal(err)
	}
	watchOn(t, w, true)
	if err := (&Linker{Store: w.s, Vault: w.v}).ReadWatchHistory(ctx); err == nil {
		t.Fatal("no error from a failed profile list")
	}
	if got := watchRows(t, w); len(got) != 0 {
		t.Fatalf("rows %v after a failed pass", got)
	}
}
