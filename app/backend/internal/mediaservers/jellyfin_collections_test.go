package mediaservers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// boxedServer is a Jellyfin whose movies and show are in a collection, with
// the show in a second library too. As Jellyfin 12.2 does for an API key, it
// lists the collection in place of the titles in it, in one library as well,
// unless told not to. ana watched a movie and only the episode in watched.
func boxedServer(t *testing.T, watched string) *httptest.Server {
	type item = map[string]any
	video := []item{{"Path": "/d/x.mkv", "MediaStreams": []item{{"Type": "Video", "Codec": "hevc", "Width": 1920, "Height": 1080}}}}
	all := []item{
		{"Id": "m1", "Type": "Movie", "lib": "1", "boxed": true, "ProviderIds": item{"Tmdb": "603"}, "MediaSources": video},
		{"Id": "m2", "Type": "Movie", "lib": "1", "boxed": true, "ProviderIds": item{"Tmdb": "604"}, "MediaSources": video},
		{"Id": "s1", "Type": "Series", "lib": "2", "boxed": true, "ProviderIds": item{"Tvdb": "100"}},
		{"Id": "s2", "Type": "Series", "lib": "3", "ProviderIds": item{"Tvdb": "100"}},
		{"Id": "e1", "Type": "Episode", "lib": "2", "SeriesId": "s1", "ParentIndexNumber": 1, "IndexNumber": 1, "MediaSources": video},
		{"Id": "e2", "Type": "Episode", "lib": "3", "SeriesId": "s2", "ParentIndexNumber": 1, "IndexNumber": 2, "MediaSources": video},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		types := strings.Split(q.Get("IncludeItemTypes"), ",")
		var out []item
		switch r.URL.Path {
		case "/Library/VirtualFolders":
			_, _ = w.Write([]byte(`[{"Name":"Films","CollectionType":"movies","ItemId":"1"},{"Name":"TV","CollectionType":"tvshows","ItemId":"2"},{"Name":"TV 2","CollectionType":"tvshows","ItemId":"3"}]`))
			return
		case "/Users":
			_, _ = w.Write([]byte(`[{"Id":"u1","Name":"ana"}]`))
			return
		case "/Users/u1/Items":
			for _, it := range all {
				if p := q.Get("ParentId"); p != "" && p != it["SeriesId"] {
					continue
				}
				if it["Id"] == "m1" || it["Id"] == watched {
					out = append(out, it)
				}
			}
		case "/Items":
			grouped := false
			for _, it := range all {
				if !slices.Contains(types, it["Type"].(string)) || q.Get("ParentId") != "" && q.Get("ParentId") != it["lib"] {
					continue
				}
				if it["boxed"] != nil && q.Get("CollapseBoxSetItems") != "false" {
					if !grouped {
						out = append(out, item{"Id": "box", "Type": "BoxSet", "ProviderIds": item{}})
					}
					grouped = true
					continue
				}
				out = append(out, it)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		total := len(out)
		if n, err := strconv.Atoi(q.Get("StartIndex")); err == nil {
			out = out[min(n, total):]
		}
		if n, err := strconv.Atoi(q.Get("Limit")); err == nil {
			out = out[:min(n, len(out))]
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Items": out, "TotalRecordCount": total})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func addBoxed(t *testing.T, w *world, srv *httptest.Server) (*Linker, domain.MediaServer) {
	t.Helper()
	m, err := Add(context.Background(), w.s, w.v, Input{Name: "Home", Kind: "jellyfin", URL: srv.URL, Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return &Linker{Store: w.s, Vault: w.v, Paused: true}, m
}

// #3016: a title in a Jellyfin collection counts like any other wherever the
// server's titles are listed.
func TestJellyfinCollectionHidesNoTitle(t *testing.T) {
	smallPages(t)
	ctx := context.Background()
	w := newWorld(t)
	l, m := addBoxed(t, w, boxedServer(t, "e1"))

	t.Run("Leaving soon", func(t *testing.T) {
		var got []string
		keys := map[string]int64{"movie|tmdb:603": 1, "show|tvdb:100": 2}
		if err := l.jellyCopies(ctx, m, keys, func(item string, _ int64) { got = append(got, item) }); err != nil {
			t.Fatal(err)
		}
		if strings.Join(got, ",") != "m1,s1,s2" {
			t.Fatalf("found %v", got)
		}
	})
	t.Run("quality the server holds", func(t *testing.T) {
		if err := saveOwnedLibraries(ctx, w.s, m.ID, []string{"1", "2"}, domain.System); err != nil {
			t.Fatal(err)
		}
		if err := l.saveCopies(ctx, m, []string{"1", "2"}); err != nil {
			t.Fatal(err)
		}
		for kind, ids := range map[string]map[string]string{"movie": {"tmdb": "603"}, "show": {"tvdb": "100"}} {
			if got, err := mediafiles.ServerCopies(ctx, w.s.Read(), kind, ids); err != nil || len(got) != 1 {
				t.Errorf("%s: %v %v, want one copy", kind, got, err)
			}
		}
	})
	t.Run("library count", func(t *testing.T) {
		if n, ok := l.libraryCount(ctx, m, Library{Key: "1", Kind: "movie"}); !ok || n != 2 {
			t.Errorf("%d %v, want 2", n, ok)
		}
	})
}

// #3016: Never watched leaves a watched show alone when it is in a collection,
// and when the copy somebody watched is the one in a second library.
func TestCleanupKeepsShowWatchedOnJellyfin(t *testing.T) {
	smallPages(t)
	for _, tc := range []struct {
		name, watched string
		picked        int
	}{
		{"nobody watched it", "", 1},
		{"watched, in a collection", "e1", 0},
		{"watched in the second library", "e2", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			w, _, _, c, _ := episodeWorld(t)
			l, _ := addBoxed(t, w, boxedServer(t, tc.watched))
			if err := l.ReadWatchHistory(ctx); err != nil {
				t.Fatal(err)
			}
			p, err := c.Preview(ctx, CleanupRule{Name: "r", Kind: "show", State: "on", GraceDays: 3, Conditions: CleanupConditions{AddedUnwatchedDays: intp(0)}})
			if err != nil || p.Unread || len(p.Matches) != tc.picked {
				t.Fatalf("picked %+v (unread %v) %v, want %d", p.Matches, p.Unread, err, tc.picked)
			}
		})
	}
}

// A season pack widens for a watched episode in either copy of the show.
func TestWatchedEpisodesInEveryJellyfinCopy(t *testing.T) {
	smallPages(t)
	for watched, want := range map[string][2]int{"e1": {1, 1}, "e2": {1, 2}} {
		l, m := addBoxed(t, newWorld(t), boxedServer(t, watched))
		got, err := l.watchedEpisodes(context.Background(), &watchedOn{m: m}, 0, []string{"tvdb:100"})
		if err != nil || len(got) != 1 || got[0] != want {
			t.Errorf("%s: %v %v, want %v", watched, got, err, want)
		}
	}
}

// Ids that name two Library titles count for the same one on every read: the
// tvdb id decides, then the tmdb id.
func TestJellyfinIDsNamingTwoTitles(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Items":
			_, _ = w.Write([]byte(`{"Items":[{"Id":"s1","ProviderIds":{"Tmdb":"7","Tvdb":"100","Imdb":"tt9"}}]}`))
		case "/Users":
			_, _ = w.Write([]byte(`[{"Id":"u1","Name":"ana"}]`))
		default:
			_, _ = w.Write([]byte(`{"Items":[{"Type":"Episode","SeriesId":"s1","ParentIndexNumber":1,"IndexNumber":1},{"Type":"Movie","ProviderIds":{"Imdb":"tt5","Tmdb":"5"}}]}`))
		}
	}))
	t.Cleanup(srv.Close)
	l, m := addBoxed(t, newWorld(t), srv)
	keys := map[string]int64{"show|tmdb:7": 1, "show|tvdb:100": 2, "show|imdb:tt9": 3, "movie|imdb:tt5": 4, "movie|tmdb:5": 5}
	for range 30 { // the ids come from a map, in any order
		p, err := l.jellyWatchPass(context.Background(), m, keys)
		if err != nil || p.rows[watchStateKey{"u1", 2, 1, 1}] == nil || p.rows[watchStateKey{"u1", 5, 0, 0}] == nil {
			t.Fatalf("%v %v", p.rows, err)
		}
		if got := jellyTitle(jellyEntry{Type: "Movie", ProviderIDs: map[string]string{"Imdb": "tt5", "Tmdb": "5"}}, keys); got != 5 {
			t.Fatalf("Leaving soon: title %d", got)
		}
	}
}
