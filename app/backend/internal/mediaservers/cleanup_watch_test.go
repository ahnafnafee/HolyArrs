package mediaservers

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func putWatchServer(t *testing.T, w *world, m domain.MediaServer) domain.MediaServer {
	t.Helper()
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error { return insertServer(tx, &m, domain.System) }); err != nil {
		t.Fatal(err)
	}
	return m
}

// Watch rules wait only for a server whose watch history is read. One that is
// switched off or only told to refresh never is, so it must not hold them.
func TestCleanupWaitsOnlyForServersItReads(t *testing.T) {
	for _, c := range []struct {
		name string
		m    domain.MediaServer
		held bool
	}{ // each beside a Plex and a Jellyfin server that were read
		{"plex", domain.MediaServer{Kind: "plex", URL: "http://a.test", Enabled: true}, true},
		{"jellyfin", domain.MediaServer{Kind: "jellyfin", URL: "http://a.test", Enabled: true}, true},
		{"emby", domain.MediaServer{Kind: "emby", URL: "http://a.test", Enabled: true}, true},
		{"silo", domain.MediaServer{Kind: "silo", URL: "http://a.test", Enabled: true}, true},
		{"kodi", domain.MediaServer{Kind: "kodi", URL: "http://a.test", Enabled: true}, true},
		{"plugin", domain.MediaServer{Kind: "plugin", URL: "plugin://tofa", Enabled: true}, true},
		{"subsonic", domain.MediaServer{Kind: "subsonic", URL: "http://a.test", Enabled: true}, false},
		{"plex switched off", domain.MediaServer{Kind: "plex", URL: "http://a.test"}, false},
		{"jellyfin switched off", domain.MediaServer{Kind: "jellyfin", URL: "http://a.test"}, false},
		{"plugin switched off", domain.MediaServer{Kind: "plugin", URL: "plugin://tofa"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _, cl, _ := cleanupWorld(t, 4)
			c.m.Name = "Extra"
			putWatchServer(t, w, c.m)
			r := saveRule(t, w, CleanupRule{GraceDays: 3, Conditions: CleanupConditions{LastWatchedDays: intp(0)}})
			p, err := cl.Preview(context.Background(), r)
			if err != nil || p.Unread != c.held || (len(p.Matches) == 0) != c.held {
				t.Fatalf("unread=%v matches=%d (%v), want held=%v", p.Unread, len(p.Matches), err, c.held)
			}
		})
	}
}

// With no server left to read, nothing says what was watched: Never watched
// must not pick what a switched-off server knew nothing about.
func TestCleanupWaitsWithNoServerToRead(t *testing.T) {
	for name, q := range map[string]string{
		"all switched off": "UPDATE media_servers SET enabled = 0",
		"all removed":      "DELETE FROM media_servers",
		"only a music one": "UPDATE media_servers SET kind = 'subsonic'",
	} {
		t.Run(name, func(t *testing.T) {
			w, _, cl, calls := cleanupWorld(t, 8)
			film := addMovie(t, w, "Asked for")
			backdate(t, w)
			execSQL(t, w, q)
			cl.AskedBy = func(context.Context) (map[int64][]int64, error) { return map[int64][]int64{film: {9}}, nil }
			cl.Now = func() time.Time { return time.Now().AddDate(0, 0, 3) }
			markWatchRead(t, w, cl.now())
			saveRule(t, w, CleanupRule{Conditions: CleanupConditions{AddedUnwatchedDays: intp(1), AskedBy: []int64{9}}})
			if res, err := cl.Run(context.Background(), domain.System); err != nil || res.Marked+res.Removed != 0 || len(*calls) != 0 {
				t.Fatalf("%+v %v", res, err)
			}
		})
	}
}

// A server that gets the id of a removed one has not been read yet.
func TestCleanupNewServerWithAnOldID(t *testing.T) {
	w, _, cl, _ := cleanupWorld(t, 4)
	ctx := context.Background()
	old := putWatchServer(t, w, domain.MediaServer{Name: "Extra", Kind: "plex", URL: "http://a.test", Enabled: true})
	markWatchRead(t, w, cl.now())
	if why, err := watchHistoryOld(ctx, w.s.Read(), cl.now(), watchStale); err != nil || why != "" {
		t.Fatalf("read a moment ago: %q %v", why, err)
	}
	if err := Remove(ctx, w.s, w.v, old.ID); err != nil {
		t.Fatal(err)
	}
	m := putWatchServer(t, w, domain.MediaServer{Name: "Again", Kind: "jellyfin", URL: "http://b.test", Enabled: true})
	if m.ID != old.ID {
		t.Fatalf("id %d, want %d again", m.ID, old.ID)
	}
	if why, err := watchHistoryOld(ctx, w.s.Read(), cl.now(), watchStale); err != nil || why != "Again has not been read yet" {
		t.Fatalf("a new server counts as read: %q %v", why, err)
	}
}

// Someone watched a title while its server was away: once the server is read
// again the title comes off Leaving soon, and nothing was deleted meanwhile.
func TestCleanupServerBackAfterWeeks(t *testing.T) {
	for _, grace := range []int{0, 3} {
		t.Run(strconv.Itoa(grace), func(t *testing.T) {
			w, _, cl, calls := cleanupWorld(t, 5)
			ctx := context.Background()
			start := cl.now().AddDate(0, 0, 2) // the files arrived today
			cl.Now = func() time.Time { return start }
			markWatchRead(t, w, start)
			var film int64
			if err := w.s.Read().QueryRowContext(ctx, "SELECT id FROM titles WHERE name = 'Filler 0'").Scan(&film); err != nil {
				t.Fatal(err)
			}
			for i := 1; i < 5; i++ {
				var id int64
				_ = w.s.Read().QueryRowContext(ctx, "SELECT id FROM titles WHERE name = ?", "Filler "+strconv.Itoa(i)).Scan(&id)
				seen(t, w, "Jelly", "u1", "ana", id, 0, 0)
			}
			saveRule(t, w, CleanupRule{GraceDays: grace, Conditions: CleanupConditions{AddedUnwatchedDays: intp(1)}})
			if grace > 0 {
				if res, err := cl.Run(ctx, domain.System); err != nil || res.Marked != 1 || res.Removed != 0 {
					t.Fatalf("marked while fresh: %+v %v", res, err)
				}
			}
			if n := eventsOf(t, w, domain.EventCleanupStopped); n != 0 {
				t.Fatalf("%d times held back while fresh", n)
			}
			for _, d := range []int{4, 10, 21} {
				cl.Now = func() time.Time { return start.AddDate(0, 0, d) }
				if res, err := cl.Run(ctx, domain.System); err != nil || res.Removed != 0 || res.Marked != 0 || res.Unmarked != 0 || len(*calls) != 0 {
					t.Fatalf("day %d: %+v %v", d, res, err)
				}
			}
			if n := eventsOf(t, w, domain.EventCleanupStopped); n != 3 { // each run says so
				t.Fatalf("held back %d times, want 3", n)
			}
			evs, _, err := w.s.Events(ctx, database.EventFilter{Kinds: []string{domain.EventCleanupStopped}}) // and names the server
			if err != nil || len(evs) == 0 || evs[0].Summary != "Clean-up rules that use the watch history were held back: Plex has not been read for 48 hours" {
				t.Fatalf("History says %+v %v", evs, err)
			}
			seen(t, w, "Plex", "22", "ana", film, 0, 0)
			markWatchRead(t, w, cl.now())
			res, err := cl.Run(ctx, domain.System)
			if err != nil || res.Removed != 0 || len(*calls) != 0 {
				t.Fatalf("back: %+v %v", res, err)
			}
			if marks, _ := listCleanupMarks(ctx, w.s.Read()); len(marks) != 0 {
				t.Fatalf("still leaving: %+v", marks)
			}
		})
	}
}

// Rules without a watch condition never wait for the watch history, and an
// episode rule with one does.
func TestCleanupStaleOnlyWatchRules(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	s := episodeSnap(now)
	newest := CleanupRule{Kind: "show", AppliesTo: "episodes", Conditions: CleanupConditions{KeepNewest: intp(1)}}
	both := CleanupRule{Kind: "show", AppliesTo: "episodes", Conditions: CleanupConditions{KeepNewest: intp(1), FinishedBy: &FinishedBy{People: []string{"1:ana"}, Days: 30}}}
	asked := CleanupRule{Kind: "show", Conditions: CleanupConditions{AskedBy: []int64{9}}}
	s.askers[5], s.askerAccts[9] = []int64{9}, []watchAccount{{1, "ana"}}
	a, b, k := len(pickedEpisodes(newest, s, now)), len(pickedEpisodes(both, s, now)), len(picked(asked, s, now))
	if a == 0 || b == 0 || k == 0 {
		t.Fatalf("fresh: %d %d %d", a, b, k)
	}
	s.watchUnread = true
	if x, y, z := len(pickedEpisodes(newest, s, now)), len(pickedEpisodes(both, s, now)), len(picked(asked, s, now)); x != a || y != 0 || z != k {
		t.Fatalf("stale: %d %d %d, want %d 0 %d", x, y, z, a, k)
	}
}

// A due episode waits like a title, and goes once its server is read.
func TestCleanupStaleEpisodesWait(t *testing.T) {
	w, show, _, cl, calls := episodeWorld(t)
	ctx := context.Background()
	seen(t, w, "Plex", "22", "ana", show, 1, 1)
	start := cl.now()
	markWatchRead(t, w, start)
	saveRule(t, w, CleanupRule{Kind: "show", AppliesTo: "episodes", GraceDays: 3, Conditions: CleanupConditions{FinishedBy: &FinishedBy{Days: 0}}})
	res, err := cl.Run(ctx, domain.System)
	if err != nil || res.Marked != 1 {
		t.Fatalf("first: %+v %v", res, err)
	}
	cl.Now = func() time.Time { return start.AddDate(0, 0, 20) }
	if res, err = cl.Run(ctx, domain.System); err != nil || res.RemovedEpisodes != 0 || res.Unmarked != 0 {
		t.Fatalf("away: %+v %v", res, err)
	}
	n := len(*calls)
	markWatchRead(t, w, cl.now())
	if res, err = cl.Run(ctx, domain.System); err != nil || res.RemovedEpisodes != 1 || len(*calls) <= n {
		t.Fatalf("back: %+v %v", res, err)
	}
}

// The run reads the watch history first when the last read is not from just
// now, so a film watched since then stays. A server that fails keeps its old
// rows, which count until they are two days old.
func TestCleanupReadsWatchHistoryFirst(t *testing.T) {
	never, asked := CleanupConditions{AddedUnwatchedDays: intp(1), AskedBy: []int64{9}}, CleanupConditions{AskedBy: []int64{9}}
	for _, c := range []struct {
		name    string
		rule    CleanupConditions
		fails   bool
		hours   int  // since the last read
		read    bool // the play on the server is known after the run
		removed int
	}{
		{"off for a day", never, false, 40, true, 0},
		{"off for a week", never, false, 7 * 24, true, 0},
		{"read just now", never, false, 1, false, 1},
		{"the server fails, read yesterday", never, true, 40, false, 1},
		{"the server fails, read days ago", never, true, 60, false, 0},
		{"a rule that does not use it", asked, false, 40, false, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, movie, cl, _ := cleanupWorld(t, 8)
			ctx := context.Background()
			key := tok
			if c.fails {
				key = "refused"
			}
			srv := jellyHistoryServer(t, "jellyfin", nil)
			execSQL(t, w, "DELETE FROM media_servers") // and what was watched there
			if _, err := Add(ctx, w.s, w.v, Input{Name: "Home", Kind: "jellyfin", URL: srv.URL, Token: key}, domain.System); err != nil {
				t.Fatal(err)
			}
			old := database.FormatTime(time.Now().AddDate(0, 0, -10))
			execSQL(t, w, "UPDATE files SET added_at = ? WHERE version_id IN (SELECT id FROM versions WHERE title_id = ?)", old, movie)
			cl.AskedBy = func(context.Context) (map[int64][]int64, error) { return map[int64][]int64{movie: {9}}, nil }
			cl.Now = time.Now
			markWatchRead(t, w, time.Now().Add(-time.Duration(c.hours)*time.Hour))
			cl.SetLinker(&Linker{Store: w.s, Vault: w.v})
			saveRule(t, w, CleanupRule{Conditions: c.rule})
			res, err := cl.Run(ctx, domain.System)
			if err != nil || res.Removed != c.removed || (len(watchRows(t, w)) > 0) != c.read {
				t.Fatalf("%+v %v, watched %v", res, err, watchRows(t, w))
			}
		})
	}
}

// A rule turned off while the run reads the watch history deletes nothing.
func TestCleanupRuleOffDuringTheRead(t *testing.T) {
	for _, off := range []bool{false, true} {
		t.Run(strconv.FormatBool(off), func(t *testing.T) {
			w, movie, cl, calls := cleanupWorld(t, 8)
			ctx := context.Background()
			var rule CleanupRule
			var once sync.Once
			real := jellyHistoryServer(t, "jellyfin", nil)
			srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				once.Do(func() {
					if rule.State = "off"; off {
						if err := updateCleanupRule(ctx, w.s, &rule, domain.System); err != nil {
							t.Error(err)
						}
					}
				})
				real.Config.Handler.ServeHTTP(rw, r)
			}))
			defer srv.Close()
			execSQL(t, w, "DELETE FROM media_servers")
			if _, err := Add(ctx, w.s, w.v, Input{Name: "Home", Kind: "jellyfin", URL: srv.URL, Token: tok}, domain.System); err != nil {
				t.Fatal(err)
			}
			cl.Now = time.Now
			markWatchRead(t, w, time.Now().Add(-40*time.Hour))
			cl.AskedBy = func(context.Context) (map[int64][]int64, error) { return map[int64][]int64{movie: {9}}, nil }
			cl.SetLinker(&Linker{Store: w.s, Vault: w.v})
			rule = saveRule(t, w, CleanupRule{Conditions: CleanupConditions{LastWatchedDays: intp(0)}})
			want := 1
			if off {
				want = 0
			}
			res, err := cl.Run(ctx, domain.System)
			if err != nil || res.Removed != want || (len(*calls) > 0) == off || len(watchRows(t, w)) == 0 {
				t.Fatalf("%+v %v, watched %v", res, err, watchRows(t, w))
			}
		})
	}
}

// A server at a new address has not been read there yet, also when a read of the
// old address ends after the change. A new name changes nothing.
func TestWatchReadForgottenWithTheAddress(t *testing.T) {
	w, _, cl, _ := cleanupWorld(t, 1)
	ctx := context.Background()
	m := putWatchServer(t, w, domain.MediaServer{Name: "Extra", Kind: "jellyfin", URL: "http://a.test", Enabled: true})
	for _, c := range []struct {
		in   Input
		held bool
	}{
		{Input{Name: "Extra 2", Kind: "jellyfin", URL: "http://a.test"}, false},
		{Input{Name: "Extra 2", Kind: "jellyfin", URL: "http://a.test/second"}, true},
		{Input{Name: "Extra 2", Kind: "jellyfin", URL: "http://b.test", Token: tok}, true},
	} {
		markWatchRead(t, w, cl.now())
		on, began := true, withMatchGen(ctx, w.s.Read())
		c.in.Enabled = &on
		if _, err := Change(ctx, w.s, w.v, m.ID, c.in, domain.System); err != nil {
			t.Fatal(err)
		}
		if err := replaceWatchState(began, w.s, m.ID, nil, cl.now()); err != nil {
			t.Fatal(err)
		}
		if why, err := watchHistoryOld(ctx, w.s.Read(), cl.now(), watchStale); err != nil || (why != "") != c.held {
			t.Fatalf("%s: %q %v, want held=%v", c.in.URL, why, err, c.held)
		}
	}
}

// A server moved while it is read keeps nothing of that read.
func TestWatchHistoryServerMovedDuringTheRead(t *testing.T) {
	for _, move := range []bool{false, true} {
		t.Run(strconv.FormatBool(move), func(t *testing.T) {
			w, _, _, _ := cleanupWorld(t, 0)
			ctx, on := context.Background(), true
			execSQL(t, w, "DELETE FROM media_servers")
			var (
				m   domain.MediaServer
				err error
			)
			var once sync.Once
			real := jellyHistoryServer(t, "jellyfin", nil)
			srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				once.Do(func() {
					if move {
						if _, err := Change(ctx, w.s, w.v, m.ID, Input{Name: "Home", Kind: "jellyfin", URL: m.URL + "/new", Enabled: &on}, domain.System); err != nil {
							t.Error(err)
						}
					}
				})
				real.Config.Handler.ServeHTTP(rw, r)
			}))
			defer srv.Close()
			m, err = Add(ctx, w.s, w.v, Input{Name: "Home", Kind: "jellyfin", URL: srv.URL, Token: tok}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			if err := (&Linker{Store: w.s, Vault: w.v}).ReadWatchHistory(ctx); err != nil {
				t.Fatal(err)
			}
			why, err := watchHistoryOld(ctx, w.s.Read(), time.Now(), watchStale)
			if err != nil || (why != "") != move || (len(watchRows(t, w)) == 0) != move {
				t.Fatalf("%q %v, watched %v", why, err, watchRows(t, w))
			}
		})
	}
}

// A read that waits for another one gives up when its time is over.
func TestWatchHistoryReadWaitEnds(t *testing.T) {
	w := newWorld(t)
	watchOn(t, w, true)
	l := &Linker{Store: w.s, Vault: w.v}
	l.reading.Lock()
	defer l.reading.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := l.ReadWatchHistory(ctx); err == nil {
		t.Fatal("it did not give up")
	}
}
