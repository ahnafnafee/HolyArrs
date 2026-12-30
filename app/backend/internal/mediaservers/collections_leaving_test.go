package mediaservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// collServer is a Jellyfin or Emby with The Matrix twice (two libraries),
// Severance, and whatever is in its Leaving soon collection.
type collServer struct {
	*httptest.Server
	mu      sync.Mutex
	exists  bool
	members []string
	writes  int
	down    bool
	lose    bool   // writes happen, the answer is lost
	only    string // the library holds only this movie
}

func newCollServer(t *testing.T) *collServer {
	p := &collServer{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		q := r.URL.Query()
		var ids []string
		if s := q.Get("Ids"); s != "" {
			ids = strings.Split(s, ",")
		}
		type item = map[string]any
		answer := func(items []item) { _ = json.NewEncoder(w).Encode(map[string]any{"Items": items}) }
		switch {
		case r.Method == "GET" && q.Get("IncludeItemTypes") == "BoxSet":
			list := []item{{"Id": "other", "Name": "Favourites"}}
			if p.exists {
				list = append(list, item{"Id": "box", "Name": "Leaving soon"})
			}
			answer(list)
		case r.Method == "GET" && q.Get("ParentId") == "box":
			list := []item{}
			// As Jellyfin 12.2 does for an API key: empty unless recursive.
			for _, id := range p.members {
				if q.Get("Recursive") != "true" {
					break
				}
				list = append(list, item{"Id": id})
			}
			answer(list)
		case r.Method == "GET" && q.Get("IncludeItemTypes") == "Movie,Series" && q.Get("ParentId") == "":
			if q.Get("StartIndex") != "0" {
				answer([]item{})
				return
			}
			all := []item{
				{"Id": "m1", "Type": "Movie", "ProviderIds": map[string]string{"Tmdb": "603"}},
				{"Id": "m2", "Type": "Movie", "ProviderIds": map[string]string{"Imdb": "tt0133093"}},
				{"Id": "s1", "Type": "Series", "ProviderIds": map[string]string{"Tvdb": "100"}},
			}
			if p.only != "" {
				all = slices.DeleteFunc(all, func(it item) bool { return it["Type"] == "Movie" && it["Id"] != p.only })
			}
			answer(all)
		case r.Method == "POST" && r.URL.Path == "/Collections":
			if q.Get("Name") != "Leaving soon" || len(ids) == 0 || p.exists {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			p.exists, p.members, p.writes = true, ids, p.writes+1
			if p.lose {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_ = json.NewEncoder(w).Encode(item{"Id": "box"})
		case r.Method == "POST" && r.URL.Path == "/Collections/box/Items":
			p.members, p.writes = append(p.members, ids...), p.writes+1
		case r.Method == "DELETE" && r.URL.Path == "/Collections/box/Items":
			p.members = slices.DeleteFunc(p.members, func(m string) bool { return slices.Contains(ids, m) })
			p.writes++
		default:
			t.Errorf("unexpected call %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *collServer) in() ([]string, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	got := slices.Clone(p.members)
	slices.Sort(got)
	return got, p.writes
}

func collWorld(t *testing.T, kind string) (*collServer, *Linker, int64, int64) {
	t.Helper()
	w := newWorld(t)
	movie, show := watchTitles(t, w)
	p := newCollServer(t)
	if _, err := Add(context.Background(), w.s, w.v, Input{Name: kind, Kind: kind, URL: p.URL, Token: tok}, domain.System); err != nil {
		t.Fatal(err)
	}
	return p, &Linker{Store: w.s, Vault: w.v}, movie, show
}

func leave(t *testing.T, l *Linker, ids ...int64) {
	t.Helper()
	want := map[int64]bool{}
	for _, id := range ids {
		want[id] = true
	}
	if err := l.LeavingSoonLabels(context.Background(), want); err != nil {
		t.Fatal(err)
	}
}

func wantIn(t *testing.T, p *collServer, want ...string) int {
	t.Helper()
	got, writes := p.in()
	if !slices.Equal(got, want) {
		t.Fatalf("collection holds %v, want %v", got, want)
	}
	return writes
}

// Every copy of a leaving title goes into the Leaving soon collection and
// comes out again; what a person added stays, and the collection stays.
func TestLeavingSoonCollection(t *testing.T) {
	for _, kind := range []string{"jellyfin", "emby"} {
		t.Run(kind, func(t *testing.T) {
			p, l, movie, show := collWorld(t, kind)
			leave(t, l)
			if _, writes := p.in(); writes != 0 || p.exists {
				t.Fatal("made a collection with nothing leaving")
			}
			leave(t, l, movie)
			writes := wantIn(t, p, "m1", "m2")
			leave(t, l, movie)
			if again := wantIn(t, p, "m1", "m2"); again != writes {
				t.Fatal("added twice")
			}
			p.members = append(p.members, "hand")
			leave(t, l, movie, show)
			wantIn(t, p, "hand", "m1", "m2", "s1")
			leave(t, l, show)
			wantIn(t, p, "hand", "s1")
			leave(t, l)
			wantIn(t, p, "hand")
			if !p.exists {
				t.Fatal("collection gone")
			}
		})
	}
}

// An item a person put in the collection first is theirs: it stays when the
// title leaves the list. One a person took out is not put back.
func TestLeavingSoonCollectionHandChanges(t *testing.T) {
	p, l, movie, _ := collWorld(t, "jellyfin")
	p.exists, p.members = true, []string{"m1"}
	leave(t, l, movie)
	wantIn(t, p, "m1", "m2")
	leave(t, l)
	wantIn(t, p, "m1")
	p.members = nil
	leave(t, l, movie)
	p.members = []string{"m1"} // m2 taken out by hand
	leave(t, l, movie)
	wantIn(t, p, "m1")
}

// A collection deleted by hand is made again while titles are leaving, and a
// server that is away is tried again on the next run.
func TestLeavingSoonCollectionGoneAndServerAway(t *testing.T) {
	p, l, movie, _ := collWorld(t, "jellyfin")
	leave(t, l, movie)
	p.exists, p.members = false, nil
	leave(t, l, movie)
	wantIn(t, p, "m1", "m2")
	p.down = true
	if err := l.LeavingSoonLabels(context.Background(), map[int64]bool{}); err == nil {
		t.Fatal("no error from a server that is away")
	}
	p.down = false
	leave(t, l)
	wantIn(t, p)
}

// Turning off the last rule drops its marks at once; the next run still
// takes the Plex label and the collection entries off.
func TestCleanupRunUnmarksServersAfterLastRuleOff(t *testing.T) {
	for _, how := range []string{"off", "deleted"} {
		t.Run(how, func(t *testing.T) {
			w, movie, c, _ := cleanupWorld(t, 4)
			ctx := context.Background()
			err := w.s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec(`UPDATE titles SET source_ids = '{"tmdb":"603"}' WHERE id = ?`, movie)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			p := newCollServer(t)
			if _, err := Add(ctx, w.s, w.v, Input{Name: "jf" + strconv.Itoa(1), Kind: "jellyfin", URL: p.URL, Token: tok}, domain.System); err != nil {
				t.Fatal(err)
			}
			markWatchRead(t, w, c.now())
			c.SetLinker(&Linker{Store: w.s, Vault: w.v})
			r := saveRule(t, w, CleanupRule{GraceDays: 3, PlexLabel: true, Conditions: CleanupConditions{LastWatchedDays: intp(0)}})
			if _, err := c.Run(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			wantIn(t, p, "m1")
			if how == "off" {
				r.State = "off"
				err = updateCleanupRule(ctx, w.s, &r, domain.System)
			} else {
				err = deleteCleanupRule(ctx, w.s, r.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.Run(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			writes := wantIn(t, p)
			if _, err := c.Run(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			if again := wantIn(t, p); again != writes {
				t.Fatal("kept calling after everything was taken off")
			}
		})
	}
}

// An add whose answer is lost is still HolyArrs's own and comes out again; one
// that never happened is sent again.
func TestLeavingSoonCollectionLostAnswer(t *testing.T) {
	p, l, movie, _ := collWorld(t, "jellyfin")
	want := map[int64]bool{movie: true}
	p.lose = true
	if err := l.LeavingSoonLabels(context.Background(), want); err == nil {
		t.Fatal("no error for a lost answer")
	}
	p.lose = false
	leave(t, l)
	wantIn(t, p)
	p.members = nil
	p.down = true
	_ = l.LeavingSoonLabels(context.Background(), want)
	p.down = false
	leave(t, l, movie)
	wantIn(t, p, "m1", "m2")
}

// A copy that turns up later (a 4K version in another library) joins the
// collection on the next run.
func TestLeavingSoonCollectionLaterCopy(t *testing.T) {
	p, l, movie, _ := collWorld(t, "jellyfin")
	p.only = "m1"
	leave(t, l, movie)
	wantIn(t, p, "m1")
	p.only = ""
	leave(t, l, movie)
	wantIn(t, p, "m1", "m2")
}
