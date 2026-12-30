package arrapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A lookup by title answers each show with its TVDB id and seasons, in one
// request per result, and the same search asks no details again. Shows
// without a TVDB id come last.
func TestLookupByTitleCarriesTVDBIDAndSeasons(t *testing.T) {
	var mu sync.Mutex
	asked := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked[r.URL.Path]++
		mu.Unlock()
		switch r.URL.Path {
		case "/3/search/tv":
			_, _ = w.Write([]byte(`{"results":[{"id":2,"name":"Broken Details"},{"id":3,"name":"No TVDB"},
				{"id":1396,"name":"Breaking Bad","first_air_date":"2008-01-20"}]}`))
		case "/3/tv/1396":
			_, _ = w.Write([]byte(`{"id":1396,"name":"Breaking Bad","status":"Ended","external_ids":{"tvdb_id":81189,"imdb_id":"tt0903747"},
				"seasons":[{"season_number":0},{"season_number":1},{"season_number":2}]}`))
		case "/3/tv/3":
			_, _ = w.Write([]byte(`{"id":3,"name":"No TVDB","seasons":[{"season_number":1}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	rig := newHookRig(t)
	tmdb := &metadata.TMDB{BaseURL: srv.URL + "/3", Access: func(context.Context) (string, error) { return "k", nil }, Gap: time.Millisecond}
	app := Sonarr(Deps{Store: rig.st, Secrets: rig.vault, Library: &library.Service{Store: rig.st, Shows: metadata.ShowSources{"tmdb": tmdb}}})
	type answer struct {
		Title   string `json:"title"`
		TvdbID  int64  `json:"tvdbId"`
		Ended   bool   `json:"ended"`
		Seasons []struct {
			SeasonNumber int  `json:"seasonNumber"`
			Monitored    bool `json:"monitored"`
		} `json:"seasons"`
	}
	for pass := 1; pass <= 2; pass++ {
		rec := serveGET(app, "/sonarr/api/v3/series/lookup?term=Breaking%20Bad")
		var got []answer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 3 {
			t.Fatalf("pass %d: %d %v %s", pass, rec.Code, err, rec.Body)
		}
		bb := got[0]
		if bb.Title != "Breaking Bad" || bb.TvdbID != 81189 || !bb.Ended || len(bb.Seasons) != 3 || bb.Seasons[0].Monitored || !bb.Seasons[1].Monitored {
			t.Fatalf("pass %d: %s", pass, rec.Body)
		}
		if got[1].Title != "Broken Details" || got[1].TvdbID != 0 || len(got[1].Seasons) != 0 {
			t.Fatalf("pass %d: a result without details must stay: %s", pass, rec.Body)
		}
		if got[2].TvdbID != 0 || len(got[2].Seasons) != 1 {
			t.Fatalf("pass %d: %s", pass, rec.Body)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if asked["/3/tv/1396"] != 1 || asked["/3/tv/3"] != 1 {
		t.Fatalf("details must be asked once: %v", asked)
	}
	for p := range asked {
		if strings.Contains(p, "/season/") {
			t.Fatalf("a lookup must not read episodes: %v", asked)
		}
	}
}

// numbered is a TheTVDB stand-in whose details for the shows past quick wait
// until the lookup gives up.
type numbered struct {
	quick int
	mu    sync.Mutex
	asked []int
}

func (*numbered) SearchShows(context.Context, string) ([]metadata.Show, error) { return nil, nil }

func (s *numbered) Show(ctx context.Context, id string) (metadata.Show, error) {
	n, _ := strconv.Atoi(strings.TrimPrefix(id, "tvdb:"))
	s.mu.Lock()
	s.asked = append(s.asked, n)
	s.mu.Unlock()
	if n > s.quick {
		<-ctx.Done()
		return metadata.Show{}, ctx.Err()
	}
	return metadata.Show{Source: "tvdb", Name: "English " + strconv.Itoa(n), Seasons: []metadata.Season{{Number: 1}}}, nil
}

func (s *numbered) lookup(t *testing.T, h *handler, wait time.Duration) []metadata.Show {
	t.Helper()
	var list []metadata.Show
	var places []int
	for n := 1; n <= 30; n++ {
		list = append(list, metadata.Show{Source: "tvdb", Name: "Original", Status: "ended", IDs: map[string]string{"tvdb": strconv.Itoa(n)}})
		places = append(places, n-1)
	}
	h.Library = &library.Service{Shows: metadata.ShowSources{"tvdb": s}}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	h.fillShows(ctx, list, places)
	slices.Sort(s.asked)
	return list
}

// The best matches are asked first, so a slow source costs only the last
// ones, which stay as the search gave them. An answer kept earlier
// fills its show at any place.
func TestLookupByTitleAsksTheBestMatchesFirst(t *testing.T) {
	rig := newHookRig(t)
	h := &handler{Deps: Deps{Store: rig.st}}
	metadata.KeepOnDisk(context.Background(), rig.st, "arrseries|tvdb:12", metadata.Show{Name: "Kept", Seasons: []metadata.Season{{Number: 4}}})
	slow := &numbered{quick: 1}
	list := slow.lookup(t, h, 3*time.Second)
	if !slices.Equal(slow.asked, []int{1, 2, 3, 4, 5, 6, 7, 8, 9}) {
		t.Fatalf("asked %v", slow.asked)
	}
	if best := list[0]; best.Name != "English 1" || best.Status != "ended" || len(best.Seasons) != 1 {
		t.Fatalf("best match: %+v", best)
	}
	if list[1].Name != "Original" || len(list[1].Seasons) != 0 {
		t.Fatalf("not read in time: %+v", list[1])
	}
	if list[11].Name != "Kept" || list[11].Seasons[0].Number != 4 {
		t.Fatalf("kept: %+v", list[11])
	}
}

// TheTVDB's allowance is shared, so only the first results ask for details,
// and the same search again asks for none.
func TestLookupByTitleSparesTheTVDB(t *testing.T) {
	rig := newHookRig(t)
	h := &handler{Deps: Deps{Store: rig.st}}
	src := &numbered{quick: 30}
	for range 2 {
		list := src.lookup(t, h, time.Minute)
		if len(src.asked) != lookupMostTVDB || src.asked[9] != 10 {
			t.Fatalf("asked %v", src.asked)
		}
		if len(list[9].Seasons) != 1 || len(list[10].Seasons) != 0 || list[10].IDs["tvdb"] != "11" {
			t.Fatalf("%+v %+v", list[9], list[10])
		}
	}
}

// An answer kept for longer than a day gives way to the source's new one,
// ids too, and stands when the source fails.
func TestLookupByTitleReplacesAnOldKeptAnswer(t *testing.T) {
	for _, c := range []struct {
		down bool
		want int64
	}{{false, 200}, {true, 100}} {
		rig := newHookRig(t)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/3/search/tv":
				_, _ = w.Write([]byte(`{"results":[{"id":7,"name":"Moved"}]}`))
			case c.down:
				w.WriteHeader(http.StatusNotFound)
			default:
				_, _ = w.Write([]byte(`{"id":7,"name":"Moved","external_ids":{"tvdb_id":200},"seasons":[{"season_number":1}]}`))
			}
		}))
		defer srv.Close()
		old, _ := json.Marshal(metadata.Kept[metadata.Show]{At: time.Now().Add(-25 * time.Hour),
			V: metadata.Show{IDs: map[string]string{"tvdb": "100"}, Seasons: []metadata.Season{{Number: 1}}}})
		if err := (metadata.LookupCache{Store: rig.st}).Put(context.Background(), "arrseries|tmdb:7", old, time.Now(), time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		tmdb := &metadata.TMDB{BaseURL: srv.URL + "/3", Access: func(context.Context) (string, error) { return "k", nil }, Gap: time.Millisecond}
		app := Sonarr(Deps{Store: rig.st, Secrets: rig.vault, Library: &library.Service{Store: rig.st, Shows: metadata.ShowSources{"tmdb": tmdb}}})
		var got []struct {
			TvdbID  int64 `json:"tvdbId"`
			Seasons []any `json:"seasons"`
		}
		rec := serveGET(app, "/sonarr/api/v3/series/lookup?term=moved")
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 1 || got[0].TvdbID != c.want || len(got[0].Seasons) != 1 {
			t.Fatalf("down %v, want %d: %s", c.down, c.want, rec.Body)
		}
	}
}
