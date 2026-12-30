package mediaservers

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// fakeProvider is a plugin media server held in memory: pages are its
// watch history, one per cursor step.
type fakeProvider struct {
	pages   [][]WatchPlay
	refresh []Update
	err     error
}

func (f *fakeProvider) Health(context.Context) (string, error) { return "Tofa 1", f.err }
func (f *fakeProvider) Libraries(context.Context) ([]Library, error) {
	return []Library{{Key: "m", Title: "Films", Kind: "movie", Paths: []string{"/films"}}}, f.err
}
func (f *fakeProvider) Refresh(_ context.Context, us []Update) error {
	f.refresh = append(f.refresh, us...)
	return f.err
}
func (f *fakeProvider) People(context.Context) ([]PluginPerson, error) {
	return []PluginPerson{{ID: "u1", Name: "Ana"}}, f.err
}
func (f *fakeProvider) ItemLink(context.Context, string, []string) (string, error) {
	return "https://tofa.example/item/1", f.err
}
func (f *fakeProvider) WatchHistory(_ context.Context, cursor string) (WatchPage, error) {
	if f.err != nil {
		return WatchPage{}, f.err
	}
	i := len(cursor)
	if i >= len(f.pages) {
		return WatchPage{}, nil
	}
	p := WatchPage{Plays: f.pages[i]}
	if i+1 < len(f.pages) {
		p.Next = cursor + "x"
	}
	return p, nil
}

func TestPluginServerKind(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	for _, c := range []struct {
		url  string
		want error
	}{
		{"plugin://tofa", nil},
		{"plugin://Bad Id", ErrPluginAddress},
		{"plugin://", ErrPluginAddress},
		{"http://tofa.example", ErrPluginAddress},
	} {
		_, err := Add(ctx, w.s, w.v, Input{Name: "Tofa " + c.url, Kind: "plugin", URL: c.url}, domain.System)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: err %v, want %v", c.url, err, c.want)
		}
		if c.want != nil && !IsInputError(err) {
			t.Errorf("%s: not an input error", c.url)
		}
	}
	m, err := Add(ctx, w.s, w.v, Input{Name: "Tofa two", Kind: "plugin", URL: "plugin://tofa-2", Token: "ignored"}, domain.System)
	if err != nil || m.TokenSecretID != nil {
		t.Fatalf("plugin server kept a token: %+v %v", m, err)
	}
	if _, err := Change(ctx, w.s, w.v, m.ID, Input{Name: "Tofa two", URL: "plugin://tofa-3"}, domain.System); err != nil {
		t.Fatalf("moving to another plugin: %v", err)
	}
}

func TestPluginServerCalls(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	m, err := Add(ctx, w.s, w.v, Input{Name: "Tofa", Kind: "plugin", URL: "plugin://tofa", PathFrom: "/data", PathTo: "/srv"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeProvider{}
	l := &Linker{Store: w.s, Vault: w.v}
	if _, err := l.Test(ctx, m); !errors.Is(err, ErrPluginDown) {
		t.Fatalf("no plugin wiring: %v", err)
	}
	l.PluginServer = func(id string) Provider {
		if id != "tofa" {
			return nil
		}
		return f
	}
	if res, err := l.Test(ctx, m); err != nil || res != "Tofa 1" {
		t.Fatalf("test %q %v", res, err)
	}
	l.Queue(ctx, "/data/films/Dune", Created)
	l.Flush(ctx)
	if len(f.refresh) != 1 || f.refresh[0].Path != "/srv/films/Dune" {
		t.Fatalf("refresh %+v", f.refresh)
	}
	if libs, err := l.Libraries(ctx, m); err != nil || len(libs) != 1 {
		t.Fatalf("libraries %v %v", libs, err)
	}
	if as, err := l.ServerAccounts(ctx, m.ID); err != nil || len(as) != 1 || as[0].Name != "Ana" {
		t.Fatalf("people %v %v", as, err)
	}
	movie, _ := watchTitles(t, w)
	links, err := l.WatchLinks(ctx, movie)
	if err != nil || len(links) != 1 || links[0].Kind != "plugin" {
		t.Fatalf("links %v %v", links, err)
	}
}

func TestPluginWatchHistoryGuard(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	watchTitles(t, w)
	watchOn(t, w, true)
	m, err := Add(ctx, w.s, w.v, Input{Name: "Tofa", Kind: "plugin", URL: "plugin://tofa"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	play := func(acc string, ep int) WatchPlay {
		if ep == 0 {
			return WatchPlay{Account: acc, AccountName: strings.ToUpper(acc), Kind: "movie", IDs: []string{"tmdb:603"}, Plays: 2}
		}
		return WatchPlay{Account: acc, Kind: "episode", IDs: []string{"tvdb:100"}, Season: 1, Episode: ep, Plays: 1}
	}
	f := &fakeProvider{pages: [][]WatchPlay{
		{play("a", 0), play("a", 1), play("b", 0)},
		{play("b", 2), play("a", 0), {Account: "c", Kind: "movie", IDs: []string{"tmdb:999"}}},
	}}
	running := true
	l := &Linker{Store: w.s, Vault: w.v, PluginServer: func(string) Provider {
		if !running {
			return nil
		}
		return f
	}}
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	full := watchRows(t, w)
	if len(full) != 4 || full[0] != "a/A/episode/1x1/1" || full[1] != "a/A/movie/0x0/4" {
		t.Fatalf("rows %v", full)
	}

	lastError := func() string {
		got, err := getServer(ctx, w.s.Read(), m.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.LastError
	}
	for _, c := range []struct {
		name    string
		pages   [][]WatchPlay
		down    bool
		errLike string
	}{
		{"empty pass", nil, false, "down from 4"},
		{"shrunk pass", [][]WatchPlay{{play("a", 0)}}, false, "down from 4"},
		{"not running", nil, true, "plugin not running"},
	} {
		f.pages, running = c.pages, !c.down
		if err := l.ReadWatchHistory(ctx); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := watchRows(t, w); strings.Join(got, ",") != strings.Join(full, ",") {
			t.Errorf("%s: rows %v", c.name, got)
		}
		if !strings.Contains(lastError(), c.errLike) {
			t.Errorf("%s: last error %q", c.name, lastError())
		}
	}

	// Half or more of the last pass is a real change and is kept.
	f.pages, running = [][]WatchPlay{{play("a", 0), play("b", 0)}}, true
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	if got := watchRows(t, w); len(got) != 2 {
		t.Fatalf("rows %v", got)
	}
	people, err := cleanupPeople(ctx, w.s.Read())
	if err != nil || len(people) != 2 || people[0].server != "Tofa" {
		t.Fatalf("cleanup people %+v %v", people, err)
	}
}

// A person the owner linked on a plugin server sees that server's watch
// history as theirs, kept under the plugin's own link kind; the server is
// offered for linking only while its plugin runs.
func TestPluginServerLinkedPerson(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	watchTitles(t, w)
	watchOn(t, w, true)
	if _, err := Add(ctx, w.s, w.v, Input{Name: "Tofa", Kind: "plugin", URL: "plugin://tofa"}, domain.System); err != nil {
		t.Fatal(err)
	}
	f := &fakeProvider{pages: [][]WatchPlay{{{Account: "t1", AccountName: "ana", Kind: "movie", IDs: []string{"tmdb:603"}, Plays: 1}}}}
	running := false
	l := &Linker{Store: w.s, Vault: w.v, PluginServer: func(string) Provider {
		if !running {
			return nil
		}
		return f
	}}
	if ls, err := l.LinkServers(ctx); err != nil || len(ls) != 0 {
		t.Fatalf("stopped plugin offered: %v %v", ls, err)
	}
	running = true
	ls, err := l.LinkServers(ctx)
	if err != nil || len(ls) != 1 || ls[0].Kind != "plugin:tofa" {
		t.Fatalf("link servers %v %v", ls, err)
	}
	err = w.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES (7, 't', '{}', 't', '{}', 'Ana B', 'member', '')`); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO user_links(user_id, provider, external_id, external_name, created_at) VALUES (7, 'plugin:tofa', 't1', 'ana', 't')`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	sum, err := Watched(ctx, w.s.Read())
	if err != nil || len(sum.People) != 1 || !sum.People[0].Linked || sum.People[0].UserName != "Ana B" {
		t.Fatalf("watched %+v %v", sum.People, err)
	}
	mine, err := accountsOf(ctx, w.s.Read(), 7)
	if err != nil || len(mine) != 1 || mine[0].key != "t1" {
		t.Fatalf("mine %v %v", mine, err)
	}
}

// Music folders go to a plugin server only when it has a music library.
func TestPluginServerSkipsMusicWithoutMusicLibrary(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	m, err := Add(ctx, w.s, w.v, Input{Name: "Tofa", Kind: "plugin", URL: "plugin://tofa"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeProvider{}
	l := &Linker{Store: w.s, Vault: w.v, PluginServer: func(string) Provider { return f }}
	us := []Update{{Path: "/music/Abba", Change: Created, Kind: "artist"}, {Path: "/films/Dune", Change: Created, Kind: "movie"}}
	if err := l.Tell(ctx, m, us); err != nil {
		t.Fatal(err)
	}
	if len(f.refresh) != 1 || f.refresh[0].Kind != "movie" {
		t.Fatalf("sent %+v", f.refresh)
	}
}

// A real drop gives the same small pass twice: the second is kept, so the
// guard never holds old rows forever. Empty passes never clear them.
func TestPluginWatchGuardTakesARepeatedDrop(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	watchTitles(t, w)
	watchOn(t, w, true)
	m, err := Add(ctx, w.s, w.v, Input{Name: "Tofa", Kind: "plugin", URL: "plugin://tofa"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	movie := func(acc string) WatchPlay {
		return WatchPlay{Account: acc, Kind: "movie", IDs: []string{"tmdb:603"}, Plays: 1}
	}
	full := [][]WatchPlay{{movie("a"), movie("b"), movie("c"), movie("d")}}
	f := &fakeProvider{}
	l := &Linker{Store: w.s, Vault: w.v, PluginServer: func(string) Provider { return f }}
	for _, c := range []struct {
		name  string
		pages [][]WatchPlay
		want  int
	}{
		{"full", full, 4},
		{"shrunk once", [][]WatchPlay{{movie("a")}}, 4},
		{"shrunk again", [][]WatchPlay{{movie("a")}}, 1},
		{"full again", full, 4},
		{"empty once", nil, 4},
		{"shrunk between", [][]WatchPlay{{movie("a")}}, 4},
		{"empty", nil, 4},
		{"empty again", nil, 4},
		{"empty a third time", nil, 4},
	} {
		f.pages = c.pages
		if err := l.ReadWatchHistory(ctx); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := watchRows(t, w); len(got) != c.want {
			t.Fatalf("%s: rows %v", c.name, got)
		}
	}

	// Another plugin's empty history is its own answer: the old rows go, and
	// clean-up rules don't wait for it.
	on := true
	if _, err := Change(ctx, w.s, w.v, m.ID, Input{Name: "Tofa", Kind: "plugin", URL: "plugin://other", Enabled: &on}, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := l.ReadWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	why, err := watchHistoryOld(ctx, w.s.Read(), time.Now(), watchStale)
	if got := watchRows(t, w); err != nil || why != "" || len(got) != 0 {
		t.Fatalf("moved: %q %v, rows %v", why, err, got)
	}
}

// seenAt adds one watch row on a server, last watched at.
func seenAt(t *testing.T, w *world, server, account string, title int64, season, episode int, at time.Time) {
	t.Helper()
	kind := "episode"
	if season == 0 && episode == 0 {
		kind = "movie"
	}
	err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO watch_state(media_server_id, account_key, account_name, title_id, kind, season, episode, plays, last_watched_at, read_at)
			VALUES ((SELECT id FROM media_servers WHERE name = ?), ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			server, account, account, title, kind, season, episode, database.FormatTime(at), database.FormatTime(at))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Plugin servers' rows count in clean-up rules like any server's: their
// people must finish a title too, their plays are watches, and their pass
// never touches another server's rows.
func TestCleanupSeesPluginRows(t *testing.T) {
	w, movie, c, _ := cleanupWorld(t, 4)
	ctx := context.Background()
	if _, err := Add(ctx, w.s, w.v, Input{Name: "Tofa", Kind: "plugin", URL: "plugin://tofa"}, domain.System); err != nil {
		t.Fatal(err)
	}
	fresh := addMovie(t, w, "Fresh")
	backdate(t, w)
	now := c.Now()
	markWatchRead(t, w, now)
	err := w.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE watch_state SET last_watched_at = ?", database.FormatTime(now.AddDate(0, 0, -60)))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	pick := func(r CleanupRule) map[int64]bool {
		s, err := c.snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[int64]bool{}
		for _, id := range picked(r, s, now) {
			out[id] = true
		}
		return out
	}
	finished := CleanupRule{Kind: "movie", Conditions: CleanupConditions{FinishedBy: &FinishedBy{Days: 30}}}
	never := CleanupRule{Kind: "movie", Conditions: CleanupConditions{AddedUnwatchedDays: intp(0)}}
	last := CleanupRule{Kind: "movie", Conditions: CleanupConditions{LastWatchedDays: intp(30)}}
	before := []map[int64]bool{pick(finished), pick(never), pick(last)}
	if !before[0][movie] || !before[1][fresh] || !before[2][movie] {
		t.Fatalf("without plugin rows: %v", before)
	}

	// (a) a plugin account that has not watched the movie holds it back;
	// (b) a plugin play of the fresh movie is a watch;
	// (c) a recent plugin play beats the old Plex one.
	seenAt(t, w, "Tofa", "t9", fresh, 0, 0, now.AddDate(0, 0, -50))
	if pick(finished)[movie] {
		t.Error("(a) finished by everyone while a plugin account has not watched")
	}
	if pick(never)[fresh] {
		t.Error("(b) never watched despite a plugin play")
	}
	seenAt(t, w, "Tofa", "t9", movie, 0, 0, now.AddDate(0, 0, -1))
	if pick(last)[movie] {
		t.Error("(c) not watched in 30 days despite a recent plugin play")
	}

	// (d) a plugin pass leaves every other server's rows as they were.
	others := func() []string {
		rows, err := w.s.Read().Query(`SELECT media_server_id || '/' || account_key || '/' || title_id || '/' || COALESCE(last_watched_at, '')
			FROM watch_state WHERE media_server_id NOT IN (SELECT id FROM media_servers WHERE kind = 'plugin') ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			_ = rows.Scan(&s)
			out = append(out, s)
		}
		return out
	}
	was := others()
	f := &fakeProvider{pages: [][]WatchPlay{{{Account: "t9", Kind: "movie", IDs: []string{"tmdb:603"}, Plays: 1}}}}
	l := &Linker{Store: w.s, Vault: w.v, PluginServer: func(string) Provider { return f }}
	if err := l.ReadWatchHistory(ctx); err != nil && !strings.Contains(err.Error(), "Plex") && !strings.Contains(err.Error(), "Jelly") {
		t.Fatal(err)
	}
	if got := others(); strings.Join(got, ",") != strings.Join(was, ",") || len(got) == 0 {
		t.Fatalf("other servers' rows changed: %v -> %v", was, got)
	}
}
