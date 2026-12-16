package mediaservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// askServer answers as one media server with an "Ask for deletion"
// collection. body is picked by the request's path and query; down makes
// every call fail.
type askServer struct {
	*httptest.Server
	down atomic.Bool
}

func newAskServer(t *testing.T, body func(r *http.Request) string) *askServer {
	t.Helper()
	p := &askServer{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.down.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if r.Method != http.MethodGet {
			t.Errorf("the collection is only read, got %s %s", r.Method, r.URL)
		}
		b := body(r)
		if b == "" {
			t.Errorf("unexpected call %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, b)
	}))
	t.Cleanup(p.Close)
	return p
}

// jellyAsk holds the items (JSON objects) in its Ask for deletion collection.
func jellyAsk(items *string) func(*http.Request) string {
	return func(r *http.Request) string {
		q := r.URL.Query()
		switch {
		case q.Get("StartIndex") != "0":
			return `{"Items":[]}`
		case q.Get("IncludeItemTypes") == "BoxSet":
			return `{"Items":[{"Id":"other","Name":"Favourites"},{"Id":"ask","Name":"ask FOR deletion "}]}`
		case q.Get("ParentId") == "ask" && q.Get("Recursive") == "true":
			return `{"Items":[` + *items + `]}`
		}
		return ""
	}
}

func addAskServer(t *testing.T, w *world, kind, url string) {
	t.Helper()
	if _, err := Add(context.Background(), w.s, w.v, Input{Name: kind, Kind: kind, URL: url, Token: tok}, domain.System); err != nil {
		t.Fatal(err)
	}
}

func TestCollectionTitlesOfEveryServerKind(t *testing.T) {
	jellyItems := `{"Id":"m1","Type":"Movie","ProviderIds":{"Tmdb":"603"}},{"Id":"s1","Type":"Series","ProviderIds":{"Tvdb":"100"}}`
	plex := func(r *http.Request) string {
		switch r.URL.Path {
		case "/library/sections":
			return `<MediaContainer><Directory key="1" type="movie" title="Films"/><Directory key="2" type="artist" title="Music"/></MediaContainer>`
		case "/library/sections/1/collections":
			return `<MediaContainer><Directory ratingKey="9" title="Ask for deletion"/><Directory ratingKey="8" title="Favourites"/></MediaContainer>`
		case "/library/collections/9/children":
			// A season never picks its show.
			return `<MediaContainer><Video ratingKey="1" type="movie"><Guid id="tmdb://603"/></Video><Directory ratingKey="2" type="season"><Guid id="tvdb://100"/></Directory></MediaContainer>`
		}
		return ""
	}
	silo := func(r *http.Request) string {
		switch {
		case r.URL.Path == "/api/v2/admin/collections":
			return `{"groups":[],"items":[{"id":"c1","title":"Ask for deletion"},{"id":"c2","title":"On Home"}]}`
		case r.URL.Path == "/api/v2/admin/collections/c1/items":
			return `{"items":[{"media_item_id":"series:100"}]}`
		case r.URL.Path == "/api/v2/admin/catalog/items" && r.URL.Query().Get("type") == "movie":
			return `{"items":[{"content_id":"movie:603","tmdb_id":"603"}]}`
		case r.URL.Path == "/api/v2/admin/catalog/items":
			return `{"items":[{"content_id":"series:100","tvdb_id":"100"}]}`
		}
		return ""
	}
	for _, c := range []struct {
		kind        string
		body        func(*http.Request) string
		movie, show bool
	}{
		{"jellyfin", jellyAsk(&jellyItems), true, true},
		{"emby", jellyAsk(&jellyItems), true, true},
		{"plex", plex, true, false},
		{"silo", silo, false, true},
	} {
		t.Run(c.kind, func(t *testing.T) {
			w := newWorld(t)
			movie, show := watchTitles(t, w)
			p := newAskServer(t, c.body)
			addAskServer(t, w, c.kind, p.URL)
			l := &Linker{Store: w.s, Vault: w.v}
			got, err := l.CollectionTitles(context.Background(), " Ask for deletion")
			want := map[int64]bool{}
			if c.movie {
				want[movie] = true
			}
			if c.show {
				want[show] = true
			}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v %v, want %v", got, err, want)
			}
			p.down.Store(true)
			if _, err := l.CollectionTitles(context.Background(), "Ask for deletion"); err == nil {
				t.Fatal("a server that is away must be an error, not an empty collection")
			}
		})
	}
}

// A rule on a collection marks what is in it, holds its marks while the
// server is away, drops them when the title is taken out, and deletes only
// what is still in it when the wait is over.
func TestCleanupCollectionRule(t *testing.T) {
	w, _, c, calls := cleanupWorld(t, 8)
	ctx := context.Background()
	ids := map[string]int64{}
	for _, n := range []string{"603", "604"} {
		id := addMovie(t, w, "Asked "+n)
		ids[n] = id
		execSQL(t, w, `UPDATE titles SET source_ids = ? WHERE id = ?`, `{"tmdb":"`+n+`"}`, id)
	}
	backdate(t, w)
	items := `{"Id":"a","Type":"Movie","ProviderIds":{"Tmdb":"603"}},{"Id":"b","Type":"Movie","ProviderIds":{"Tmdb":"604"}}`
	p := newAskServer(t, jellyAsk(&items))
	addAskServer(t, w, "jellyfin", p.URL)
	c.SetLinker(&Linker{Store: w.s, Vault: w.v})
	saveRule(t, w, CleanupRule{GraceDays: 3, Conditions: CleanupConditions{InCollection: "Ask for deletion"}})

	res, err := c.Run(ctx, domain.System)
	if err != nil || res.Marked != 2 || res.Removed != 0 {
		t.Fatalf("first run: %+v %v", res, err)
	}
	before, _ := listCleanupMarks(ctx, w.s.Read())
	if m := before[ids["603"]]; !reflect.DeepEqual(m.Why, []string{"in_collection"}) {
		t.Fatalf("why %v", m.Why)
	}

	// Past the wait with the server away: nothing is deleted or unmarked.
	p.down.Store(true)
	c.Now = func() time.Time { return time.Now().AddDate(0, 0, 4) }
	if res, err = c.Run(ctx, domain.System); err != nil || res.Removed != 0 || res.Unmarked != 0 || len(*calls) != 0 {
		t.Fatalf("server away: %+v %v %v", res, err, *calls)
	}
	if after, _ := listCleanupMarks(ctx, w.s.Read()); !reflect.DeepEqual(after, before) {
		t.Fatalf("marks changed: %v, were %v", after, before)
	}

	// Back, with one title taken out of the collection.
	p.down.Store(false)
	items = `{"Id":"a","Type":"Movie","ProviderIds":{"Tmdb":"603"}}`
	res, err = c.Run(ctx, domain.System)
	if err != nil || res.Unmarked != 1 || res.Removed != 1 || len(*calls) != 1 || (*calls)[0].id != ids["603"] || !(*calls)[0].c.DeleteFiles {
		t.Fatalf("back: %+v %v %v", res, err, *calls)
	}
}

// Two servers, one away: what the other holds is still picked, and the
// marks the away server gave are held, not dropped or deleted.
func TestCleanupCollectionOneServerAway(t *testing.T) {
	w, _, c, calls := cleanupWorld(t, 8)
	ctx := context.Background()
	ids := map[string]int64{}
	for _, n := range []string{"603", "604"} {
		ids[n] = addMovie(t, w, "Asked "+n)
		execSQL(t, w, `UPDATE titles SET source_ids = ? WHERE id = ?`, `{"tmdb":"`+n+`"}`, ids[n])
	}
	backdate(t, w)
	a := `{"Id":"a","Type":"Movie","ProviderIds":{"Tmdb":"603"}}`
	b := `{"Id":"b","Type":"Movie","ProviderIds":{"Tmdb":"604"}}`
	pa, pb := newAskServer(t, jellyAsk(&a)), newAskServer(t, jellyAsk(&b))
	addAskServer(t, w, "jellyfin", pa.URL)
	if _, err := Add(ctx, w.s, w.v, Input{Name: "second", Kind: "emby", URL: pb.URL, Token: tok}, domain.System); err != nil {
		t.Fatal(err)
	}
	c.SetLinker(&Linker{Store: w.s, Vault: w.v})
	saveRule(t, w, CleanupRule{GraceDays: 3, Conditions: CleanupConditions{InCollection: "Ask for deletion"}})
	if res, err := c.Run(ctx, domain.System); err != nil || res.Marked != 2 {
		t.Fatalf("first run: %+v %v", res, err)
	}
	pb.down.Store(true)
	c.Now = func() time.Time { return time.Now().AddDate(0, 0, 4) }
	res, err := c.Run(ctx, domain.System)
	if err != nil || res.Removed != 1 || res.Unmarked != 0 || len(*calls) != 1 || (*calls)[0].id != ids["603"] {
		t.Fatalf("one away: %+v %v %v", res, err, *calls)
	}
	marks, _ := listCleanupMarks(ctx, w.s.Read())
	if _, ok := marks[ids["604"]]; !ok {
		t.Fatalf("the away server's mark was dropped: %v", marks)
	}
}

// A preview that could not read the collection does not let the rule turn on.
func TestCleanupCollectionUnreadPreviewRoute(t *testing.T) {
	w, _, c, _ := cleanupWorld(t, 4)
	items := `{"Id":"a","Type":"Movie","ProviderIds":{"Tmdb":"603"}}`
	p := newAskServer(t, jellyAsk(&items))
	addAskServer(t, w, "jellyfin", p.URL)
	c.SetLinker(&Linker{Store: w.s, Vault: w.v})
	do := cleanupMux(w, c)
	rule := `{"name":"Asked","kind":"movie","state":"preview","grace_days":7,"conditions":{"in_collection":" Ask for deletion "}}`
	rec := do(nil, "POST", "/api/v1/library/cleanup-rules", rule)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var made CleanupRule
	_ = json.Unmarshal(rec.Body.Bytes(), &made)
	if made.Conditions.InCollection != "Ask for deletion" {
		t.Fatalf("name not trimmed: %q", made.Conditions.InCollection)
	}
	path := "/api/v1/library/cleanup-rules/" + strconv.FormatInt(made.ID, 10)
	on := strings.Replace(rule, `"preview"`, `"on"`, 1)
	p.down.Store(true)
	if rec = do(nil, "GET", path+"/preview", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"unread":true`) {
		t.Fatalf("unread preview: %d %s", rec.Code, rec.Body)
	}
	if rec = do(nil, "PUT", path, on); rec.Code != http.StatusConflict {
		t.Fatalf("on after an unread preview: %d", rec.Code)
	}
	p.down.Store(false)
	if rec = do(nil, "GET", path+"/preview", ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"unread"`) {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	if rec = do(nil, "PUT", path, on); rec.Code != http.StatusOK {
		t.Fatalf("on after a read preview: %d %s", rec.Code, rec.Body)
	}
}

func TestCleanupCollectionWithoutServerAndKept(t *testing.T) {
	w, movie, c, calls := cleanupWorld(t, 4)
	ctx := context.Background()
	rule := CleanupRule{Name: "r", Kind: "movie", State: "preview", Conditions: CleanupConditions{InCollection: "Ask for deletion"}}
	// No media servers yet: nothing matches.
	if got, err := c.Preview(ctx, rule); err != nil || len(got.Matches) != 0 || got.Unread {
		t.Fatalf("%+v %v", got, err)
	}
	items := `{"Id":"a","Type":"Movie","ProviderIds":{"Tmdb":"603"}}`
	p := newAskServer(t, jellyAsk(&items))
	addAskServer(t, w, "jellyfin", p.URL)
	c.SetLinker(&Linker{Store: w.s, Vault: w.v})
	execSQL(t, w, `UPDATE titles SET source_ids = '{"tmdb":"603"}', keep = 1 WHERE id = ?`, movie)
	got, err := c.Preview(ctx, rule)
	if err != nil || len(got.Matches) != 0 || len(got.Skipped) != 1 || got.Skipped[0].Skip != "keep" || len(*calls) != 0 {
		t.Fatalf("a kept title is never picked: %+v %v", got, err)
	}
	p.down.Store(true)
	if got, err = c.Preview(ctx, rule); err != nil || !got.Unread {
		t.Fatalf("a preview says when a server could not be read: %+v %v", got, err)
	}
}

func TestCheckRuleCollection(t *testing.T) {
	ok := CleanupRule{Name: "r", Kind: "show", State: "preview", Conditions: CleanupConditions{InCollection: "Ask for deletion"}}
	if err := CheckRule(ok, false); err != nil {
		t.Fatalf("a collection needs no watch history: %v", err)
	}
	for _, name := range []string{"Leaving soon", " leaving SOON ", strings.Repeat("x", 101)} {
		bad := ok
		bad.Conditions.InCollection = name
		if CheckRule(bad, true) == nil {
			t.Fatalf("%q must be refused", name)
		}
	}
}

func execSQL(t *testing.T, w *world, query string, args ...any) {
	t.Helper()
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(query, args...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
