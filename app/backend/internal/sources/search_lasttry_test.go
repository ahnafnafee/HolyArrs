package sources

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An episode nothing usable is found for is asked once more: by words without
// season and ep, then by its running number in aired order.
func TestLastTry(t *testing.T) {
	// byWords answers only a plain search whose words are text.
	byWords := func(text string, names ...string) func(url.Values) []string {
		return func(q url.Values) []string {
			if q.Get("t") == "search" && q.Get("q") == text && !q.Has("season") && !q.Has("ep") {
				return names
			}
			return nil
		}
	}
	for _, c := range []struct {
		name, order string
		file        bool
		answer      func(url.Values) []string
		asks        int
		chosen      string
	}{
		{"filed under another number", "aired", false, byWords("Copper Valley S01E02", "Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"), 3,
			"Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"},
		{"running number in aired order", "aired", false, byWords("Copper Valley 02", "[Dodgy] Copper Valley - 02 (1080p)"), 4,
			"[Dodgy] Copper Valley - 02 (1080p)"},
		{"another show and episode are refused", "aired", false,
			byWords("Copper Valley S01E02", "Copper.Valley.Rising.S01E02.1080p.WEB-DL.H.264-QUILL", "Copper.Valley.S01E03.1080p.WEB-DL.H.264-QUILL"), 4, ""},
		{"nothing anywhere", "aired", false, byWords("x"), 4, ""},
		{"absolute order asked its number already", "absolute", false, byWords("x"), 4, ""},
		{"found by the normal search", "aired", false, func(url.Values) []string {
			return []string{"Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"}
		}, 1, "Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"},
		{"a copy in place is not searched further", "aired", true, byWords("x"), 2, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			ts := &tvServer{answer: c.answer}
			f := seedShow(t, ts.start(t), func(label string, sl *mediafiles.Slot) {
				if c.file && label == "S01E02" {
					sl.State = mediafiles.SlotBetterWanted
				}
			})
			setOrder(t, f, c.order)
			if c.file {
				addFile(t, f, f.slots["S01E02"], "Copper.Valley.S01E02.720p.HDTV.x264-OXBOW")
			}
			j := runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
			if j.State != "done" {
				t.Fatalf("job %s %+v", j.State, j.Error)
			}
			if len(ts.queries) != c.asks {
				t.Fatalf("want %d asks, got %d: %v", c.asks, len(ts.queries), ts.queries)
			}
			st := f.state(t, "S01E02")
			if c.chosen == "" {
				if st == mediafiles.SlotChosen {
					t.Fatalf("something was taken: %v", j.Result)
				}
				return
			}
			if r := relByName(t, f.fixture, c.chosen); st != mediafiles.SlotChosen || !strings.EqualFold(r.State, "chosen") {
				t.Fatalf("S01E02 %s (%s %v)", st, r.State, reasonCodes(r))
			}
		})
	}
}

// Through real searches: an automatic one makes the last try and the next does
// not; a person looking at the list in between does not use it up.
func TestLastTry_WeekThroughSearches(t *testing.T) {
	ts := &tvServer{answer: func(url.Values) []string { return nil }}
	f := seedShow(t, ts.start(t), nil)
	setOrder(t, f, "aired")
	s := &Searcher{Store: f.s}
	list := map[string]any{"by_hand": true, "choose": false}
	for i, c := range []struct {
		params map[string]any
		asks   int
	}{{list, 4}, {nil, 4}, {nil, 2}, {list, 4}} {
		before := len(ts.queries)
		runKind(t, f.fixture, s, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, c.params)
		if n := len(ts.queries) - before; n != c.asks {
			t.Fatalf("search %d: want %d asks, got %d", i+1, c.asks, n)
		}
	}
}

// A failed Download of several episodes is searched as a season first, which
// puts its Slots back to wanted: their episode searches still make the last try.
func TestLastTry_AfterAFailedPack(t *testing.T) {
	ts := &tvServer{answer: func(url.Values) []string { return nil }}
	f := seedShow(t, ts.start(t), func(label string, sl *mediafiles.Slot) {
		if label == "S01E01" || label == "S01E02" {
			sl.State = mediafiles.SlotFailed
		}
	})
	s := &Searcher{Store: f.s}
	for _, l := range []string{"S01E01", "S01E02", "S01E03"} {
		tryOf(s, f.slots[l], time.Now()).made(f.srcID)
	}
	runKind(t, f.fixture, s, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID})
	now := time.Now()
	if !tryOf(s, f.slots["S01E02"], now).due(f.srcID) || tryOf(s, f.slots["S01E03"], now).due(f.srcID) {
		t.Fatal("want the last try due for the failed episodes only")
	}
}

// A list is topped up for an episode that has a file too, and not when a
// release in it passes already.
func TestLastTry_ListRules(t *testing.T) {
	for _, file := range []bool{true, false} {
		ts := &tvServer{answer: func(url.Values) []string {
			if file {
				return nil
			}
			return []string{"Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"}
		}}
		f := seedShow(t, ts.start(t), nil)
		if file {
			addFile(t, f, f.slots["S01E02"], "Copper.Valley.S01E02.720p.HDTV.x264-OXBOW")
		}
		runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]},
			map[string]any{"by_hand": true, "choose": false})
		if got := slices.ContainsFunc(ts.queries, func(q url.Values) bool { return q.Get("t") == "search" }); got != file {
			t.Fatalf("file %v: last try %v, %v", file, got, ts.queries)
		}
	}
}

// A name with its year is looked up without it among the Library's names, and
// asked with it.
func TestLastTry_NameWithItsYear(t *testing.T) {
	ti := mediafiles.Title{Kind: "show", Name: "Copper Valley (2023)"}
	ep := &epSlot{ref: mediafiles.EpisodeRef{Season: 1, Episode: 2, Absolute: 2}}
	for _, shared := range []string{"Copper Valley", "Other"} {
		q := Query{Title: ti.Name, TV: true}
		q.other.shared = func(_ context.Context, n string) (bool, bool) { return n == shared, false }
		got := lastTryQueries(context.Background(), ti, q, ep)
		if shared == "Copper Valley" && len(got) != 1 || shared == "Other" && (len(got) != 2 || got[1].Title != "Copper Valley (2023) 02") {
			t.Fatalf("%s: %+v", shared, got)
		}
	}
}

// A person's list asks the last try too when nothing in it passes.
func TestLastTry_ChooseList(t *testing.T) {
	ts := &tvServer{answer: func(q url.Values) []string {
		if q.Get("q") == "Copper Valley S01E02" {
			return []string{"Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"}
		}
		return nil
	}}
	f := seedShow(t, ts.start(t), nil)
	runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]},
		map[string]any{"by_hand": true, "choose": false})
	relByName(t, f.fixture, "Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL")
}

// The running number is asked under the show's own name, not a short other
// name, and not when another Library show carries that name.
func TestLastTry_RunningName(t *testing.T) {
	ti := mediafiles.Title{Kind: "show", Name: "Copper Valley", Aliases: []string{"CVLY"}}
	ep := &epSlot{ref: mediafiles.EpisodeRef{Season: 1, Episode: 2, Absolute: 2}}
	for _, shared := range []bool{false, true} {
		q := Query{Title: ti.Name, TV: true}
		q.other.shared = func(context.Context, string) (bool, bool) { return shared, false }
		got := lastTryQueries(context.Background(), ti, q, ep)
		if shared && len(got) != 1 || !shared && (len(got) != 2 || got[1].Title != "Copper Valley 02") {
			t.Fatalf("shared %v: %+v", shared, got)
		}
	}
}

// A built-in site near its limit is not asked by the last try.
func TestLastTry_SiteAtItsLimit(t *testing.T) {
	c := New(Config{Format: "site", PerWindow: 10, Window: time.Hour})
	for range 3 {
		c.hits = append(c.hits, time.Now())
	}
	_, _, err := c.search(context.Background(), Query{TV: true, Title: "Copper Valley 02", byName: true, running: 2})
	if !errors.Is(err, errNotAsked) {
		t.Fatalf("asked anyway: %v", err)
	}
}

// A Library show named with its year carries the name without it too.
func TestLastTry_NameWithAYearIsShared(t *testing.T) {
	l := newSharedNames([]mediafiles.ShowName{{ID: 2, Name: "Copper Valley (2023)", Year: 2023}})
	year := 1996
	if shared, _ := l.has("Copper Valley", 1, &year); !shared {
		t.Fatal("not shared")
	}
}

// tryOf is the first query, by words, of an automatic last try of S01E02 at a
// time.
func tryOf(s *Searcher, slot int64, now time.Time) Query {
	return Query{Title: "Copper Valley", Words: "S01E02", try: &lastTryRun{lastTries: &s.lastTries, slotID: slot, now: now}}
}

// A Source is asked in the first automatic last try and then once a week, for
// each Slot on its own: two Versions of an episode do not use up each other's.
func TestLastTry_OnceAWeek(t *testing.T) {
	s := &Searcher{}
	start := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	n := map[int64]int{}
	for d := range 28 {
		now := start.AddDate(0, 0, d).Add(-time.Duration(d) * time.Minute) // a nightly run drifts
		for _, slot := range []int64{1, 2} {
			if r := tryOf(s, slot, now); r.due(7) {
				r.made(7)
				n[slot]++
				if r.Words = "S01E03"; !r.due(7) {
					t.Fatal("another query counts as asked")
				}
			}
		}
	}
	if n[1] != 4 || n[2] != 4 {
		t.Fatalf("tries in four weeks: %v", n)
	}
	if tryOf(s, 3, start.AddDate(0, 1, 0)).made(7); len(s.lastTries.at) != 1 {
		t.Fatalf("old tries are kept: %v", s.lastTries.at)
	}
}

// A Source that answers the first question of the last try and fails the second
// is asked only the second again.
func TestLastTry_EachQuestionItsWeek(t *testing.T) {
	down := true
	var asked []string
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("t") == "caps" {
			_, _ = w.Write([]byte(tvCaps))
			return
		}
		if q.Get("t") == "search" {
			asked = append(asked, q.Get("q"))
			if down && q.Get("q") == "Copper Valley 02" {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
		}
		_, _ = w.Write([]byte(tvRSS()))
	})
	f := seedShow(t, srv.URL+"/api", nil)
	setOrder(t, f, "aired")
	s := &Searcher{Store: f.s}
	for range 3 {
		runKind(t, f.fixture, s, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
		down = false
	}
	if want := []string{"Copper Valley S01E02", "Copper Valley 02", "Copper Valley 02"}; !slices.Equal(asked, want) {
		t.Fatalf("asked %q, want %q", asked, want)
	}
}

// A question whose other name was not answered is asked again next time.
func TestLastTry_OtherNameNotAnswered(t *testing.T) {
	down, asked := true, 0
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("t") == "caps":
			_, _ = w.Write([]byte(tvCaps))
		case q.Get("q") == "dou no tani S01E02":
			if asked++; down {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(tvRSS()))
		default:
			_, _ = w.Write([]byte(tvRSS()))
		}
	})
	f := seedShow(t, srv.URL+"/api", nil)
	exec(t, f.fixture, `UPDATE titles SET original_language = 'ja', aliases = '["Dou no Tani"]' WHERE id = ?`, f.titleID)
	s := &Searcher{Store: f.s}
	for i, want := range []int{1, 2, 2} {
		runKind(t, f.fixture, s, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
		if asked != want {
			t.Fatalf("after search %d: asked %d times, want %d", i+1, asked, want)
		}
		down = false
	}
}

// Of two Sources, the one that was out of reach in the last try is asked again
// the next time, and the one that answered is left alone for the week.
func TestLastTry_EachSourceItsWeek(t *testing.T) {
	const name = "Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"
	good := &tvServer{answer: func(url.Values) []string { return nil }}
	down, asked := true, 0
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("t") {
		case "caps":
			_, _ = w.Write([]byte(tvCaps))
		case "search":
			asked++
			if down {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(tvRSS(name)))
		default:
			_, _ = w.Write([]byte(tvRSS()))
		}
	})
	f := seedShow(t, good.start(t), nil)
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		var src domain.Source
		if err := database.Get(context.Background(), tx, "sources", f.srcID, &src); err != nil {
			return err
		}
		src.ID, src.Name, src.URL = 0, "Second", srv.URL+"/api"
		_, err := database.Insert(tx, "sources", &src, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s := &Searcher{Store: f.s}
	plain := func() (n int) {
		for _, q := range good.queries {
			if q.Get("t") == "search" {
				n++
			}
		}
		return n
	}
	search := func() {
		runKind(t, f.fixture, s, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
	}
	search()
	first := plain()
	if first == 0 || asked == 0 || f.state(t, "S01E02") != mediafiles.SlotWanted {
		t.Fatalf("first search: %d and %d asks, Slot %s", first, asked, f.state(t, "S01E02"))
	}
	down = false
	search()
	if plain() != first || f.state(t, "S01E02") != mediafiles.SlotChosen {
		t.Fatalf("second search: the first Source %d asks (had %d), Slot %s", plain(), first, f.state(t, "S01E02"))
	}
}

// Which searches make the last try after one was just made: an automatic one
// does not; a person's and one after a failed download do.
func TestLastTry_WhoAsks(t *testing.T) {
	for _, c := range []struct {
		name   string
		state  mediafiles.SlotState
		file   bool
		params map[string]any
		asks   int
	}{
		{"automatic", mediafiles.SlotWanted, false, nil, 2},
		{"a person", mediafiles.SlotWanted, false, map[string]any{"by_hand": true}, 4},
		{"a person, for a better copy", mediafiles.SlotBetterWanted, true, map[string]any{"by_hand": true}, 2},
		{"a person's own words", mediafiles.SlotWanted, false, map[string]any{"by_hand": true, "words": "copper"}, 1},
		{"after a failed download", mediafiles.SlotFailed, false, nil, 4},
	} {
		t.Run(c.name, func(t *testing.T) {
			ts := &tvServer{answer: func(url.Values) []string { return nil }}
			f := seedShow(t, ts.start(t), func(label string, sl *mediafiles.Slot) {
				if label == "S01E02" {
					sl.State = c.state
				}
			})
			setOrder(t, f, "aired") // gives the episodes running numbers
			if c.file {
				addFile(t, f, f.slots["S01E02"], "Copper.Valley.S01E02.720p.HDTV.x264-OXBOW")
			}
			s := &Searcher{Store: f.s}
			for _, words := range []string{"S01E02", ""} {
				made := tryOf(s, f.slots["S01E02"], time.Now())
				if made.Words = words; words == "" {
					made.Title += " 02"
				}
				made.made(f.srcID)
			}
			runKind(t, f.fixture, s, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, c.params)
			if len(ts.queries) != c.asks {
				t.Fatalf("want %d asks, got %d: %v", c.asks, len(ts.queries), ts.queries)
			}
		})
	}
}

// After a season search found nothing, each episode still gets its last try,
// though the season search has already noted it as searched.
func TestLastTry_AfterASeasonSearch(t *testing.T) {
	ts := &tvServer{answer: func(q url.Values) []string {
		if q.Get("q") == "Copper Valley S01E02" {
			return []string{"Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"}
		}
		return nil
	}}
	f := seedShow(t, ts.start(t), nil)
	s := &Searcher{Store: f.s}
	s.touchSearched(context.Background(), f.items["S01E02"])
	runKind(t, f.fixture, s, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
	if st := f.state(t, "S01E02"); st != mediafiles.SlotChosen {
		t.Fatalf("S01E02 %s after %v", st, ts.queries)
	}
}

// The running number is not the episode number: S02E01 is number 4.
func TestLastTry_RunningNumberOfALaterSeason(t *testing.T) {
	ts := &tvServer{answer: func(q url.Values) []string {
		if q.Get("q") == "Copper Valley 04" {
			return []string{"[Dodgy] Copper Valley - 01 (1080p)", "[Dodgy] Copper Valley - 04 (1080p)"}
		}
		return nil
	}}
	f := seedShow(t, ts.start(t), nil)
	setOrder(t, f, "aired")
	runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S02E01"]}, nil)
	if r := relByName(t, f.fixture, "[Dodgy] Copper Valley - 04 (1080p)"); f.state(t, "S02E01") != mediafiles.SlotChosen || r.State != "chosen" {
		t.Fatalf("S02E01 %s, release %s after %v", f.state(t, "S02E01"), r.State, ts.queries)
	}
}

// The kept-back Sources come last, and nobody is asked once something can be
// taken. A person's list asks every Source at once.
func TestLastTry_Order(t *testing.T) {
	for _, c := range []struct {
		show   bool
		doneAt int
		want   string
	}{
		{false, 9, "a/first b/first a/kept b/kept"}, {false, 2, "a/first b/first"}, {false, 0, ""}, {true, 9, "a/every b/every"},
	} {
		names := map[askPass]string{askFirst: "first", askKept: "kept", askEvery: "every"}
		var asked []string
		err := lastTry([]Query{{Title: "a"}, {Title: "b"}}, c.show, func() bool { return len(asked) >= c.doneAt },
			func(q Query) ([]found, error) { asked = append(asked, q.Title+"/"+names[q.pass]); return nil, nil }, nil)
		if got := strings.Join(asked, " "); err != nil || got != c.want {
			t.Errorf("%+v: asked %q, %v", c, got, err)
		}
	}
}

// A Source that was already asked for the number in words is only asked the
// running number.
func TestLastTry_NotTheSameTwice(t *testing.T) {
	asked := 0
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(`<caps><searching><search available="yes"/></searching></caps>`))
			return
		}
		asked++
		_, _ = w.Write([]byte(tvRSS()))
	})
	c := New(Config{URL: srv.URL, Format: "newznab", AllowLocal: true})
	q := Query{TV: true, Title: "Copper Valley", Words: "S01E02", byName: true}
	if _, _, err := c.search(context.Background(), q); !errors.Is(err, errNotAsked) || asked != 0 {
		t.Fatalf("by words: %d asks, %v", asked, err)
	}
	if _, _, err := New(Config{Format: "site"}).search(context.Background(), q); !errors.Is(err, errNotAsked) {
		t.Fatalf("a built-in site: %v", err)
	}
	q.running = 2
	if _, _, err := c.search(context.Background(), q); err != nil || asked != 1 {
		t.Fatalf("running number: %d asks, %v", asked, err)
	}
}

// With automatic downloads off, a release that passed ends the search: more
// requests could not make anything be taken.
func TestLastTry_DownloadsOff(t *testing.T) {
	ts := &tvServer{answer: func(url.Values) []string { return []string{"Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"} }}
	f := seedShow(t, ts.start(t), nil)
	setSetting(t, f.fixture, SettingAutoDownloads, "false")
	runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
	for _, q := range ts.queries {
		if q.Get("t") == "search" {
			t.Fatalf("the last try was made: %v", ts.queries)
		}
	}
}

// The other names are asked in both forms, but one another Library show
// carries is not asked with a running number.
func TestLastTry_OtherNames(t *testing.T) {
	for _, c := range []struct {
		name             string
		n                int
		alias, saved     string
		shared, sameYear bool
		want             []string
	}{
		{"own", 1, "Dou no Tani", "", false, false, []string{"Copper Valley S01E02", "dou no tani S01E02", "Copper Valley 02", "dou no tani 02"}},
		{"an English show asks none", 0, "Dou no Tani", "", false, false, []string{"Copper Valley S01E02", "Copper Valley 02"}},
		{"too short", 1, "DT", "", false, false, []string{"Copper Valley S01E02", "Copper Valley 02"}},
		{"shared, another year", 1, "Dou no Tani", "", true, false, []string{"Copper Valley S01E02", "dou no tani S01E02", "Copper Valley 02"}},
		{"shared, the same year", 1, "Dou no Tani", "", true, true, []string{"Copper Valley S01E02", "Copper Valley 02"}},
		{"saved words", 0, "Kobber", "Kobber", false, false, []string{"Copper Valley S01E02", "Kobber S01E02", "Copper Valley 02"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ts := &tvServer{answer: func(url.Values) []string { return nil }}
			cl := New(Config{URL: ts.start(t), Format: "newznab", AllowLocal: true})
			ti := mediafiles.Title{Kind: "show", Name: "Copper Valley"}
			if c.saved != "" {
				ti.SearchWords = []string{c.saved}
			}
			ep := &epSlot{ref: mediafiles.EpisodeRef{Season: 1, Episode: 2, Absolute: 2}}
			q := showQuery(ti, 1, ep)
			q.Aliases = []string{c.alias}
			q.other.n = c.n
			q.other.shared = func(_ context.Context, n string) (bool, bool) {
				return c.shared && strings.EqualFold(n, "dou no tani"), c.sameYear
			}
			for _, lq := range lastTryQueries(context.Background(), ti, q, ep) {
				if _, _, err := cl.searchNamed(context.Background(), lq, lq.other.n); err != nil {
					t.Fatal(err)
				}
			}
			var got []string
			for _, a := range ts.queries {
				if a.Get("t") != "search" || a.Has("season") || a.Has("ep") {
					t.Errorf("not by words: %v", a)
				}
				got = append(got, a.Get("q"))
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("asked %q, want %q", got, c.want)
			}
		})
	}
}

// A Source that fails only the last try is not paused; one that says it is
// asked too much is.
func TestLastTry_FailingSource(t *testing.T) {
	for _, c := range []struct {
		status int
		paused bool
	}{{http.StatusInternalServerError, false}, {http.StatusTooManyRequests, true}} {
		srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("t") {
			case "caps":
				_, _ = w.Write([]byte(tvCaps))
			case "search":
				w.WriteHeader(c.status)
			default:
				_, _ = w.Write([]byte(tvRSS()))
			}
		})
		f := seedShow(t, srv.URL+"/api", nil)
		s := &Searcher{Store: f.s}
		j := runKind(t, f.fixture, s, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
		var src domain.Source
		if err := database.Get(context.Background(), f.s.Read(), "sources", f.srcID, &src); err != nil {
			t.Fatal(err)
		}
		if !tryOf(s, f.slots["S01E02"], time.Now()).due(f.srcID) {
			t.Errorf("%d: a failed last try counts for the week", c.status)
		}
		if j.State != "done" || (src.State == "paused") != c.paused || f.state(t, "S01E02") != mediafiles.SlotWanted {
			t.Errorf("%d: job %s, Source %s, Slot %s", c.status, j.State, src.State, f.state(t, "S01E02"))
		}
	}
}
