package mediaservers

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// loadPlex is a Plex server with a movie library and a watch history that can
// change between reads. It honours updatedAt>= and viewedAt>=.
type loadPlex struct {
	mu            sync.Mutex
	movies, plays []string // "key@stamp"
	calls         []string
}

func (p *loadPlex) set(movies, plays []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.movies, p.plays, p.calls = movies, plays, nil
}

func (p *loadPlex) asked() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return strings.Join(p.calls, "\n")
}

func (p *loadPlex) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	q := r.URL.Query()
	p.calls = append(p.calls, r.URL.Path+"?"+r.URL.RawQuery)
	since := func(name string) int {
		n, _ := strconv.Atoi(q.Get(name))
		return n
	}
	var rows []string
	add := func(list []string, min int, row func(key, stamp string) string) {
		for _, e := range list {
			key, stamp, _ := strings.Cut(e, "@")
			if n, _ := strconv.Atoi(stamp); n >= min {
				rows = append(rows, row(key, stamp))
			}
		}
	}
	switch r.URL.Path {
	case "/library/metadata/nope":
		w.WriteHeader(http.StatusNotFound)
		return
	case "/accounts":
		rows = []string{`<Account id="1" name="luis"/>`}
	case "/library/sections":
		rows = []string{`<Directory key="1" type="movie" title="Movies"/>`}
	case "/library/sections/1/all":
		add(p.movies, since("updatedAt>"), func(key, stamp string) string {
			return `<Video ratingKey="` + key + `" updatedAt="` + stamp + `"><Guid id="tmdb://603"/></Video>`
		})
	case "/status/sessions/history/all":
		add(p.plays, since("viewedAt>"), func(key, stamp string) string {
			return `<Video historyKey="` + key + `" type="movie" ratingKey="50" accountID="1" viewedAt="` + stamp + `"/>`
		})
	}
	total := len(rows)
	if q.Get("X-Plex-Container-Size") == "0" {
		rows = nil
	}
	_, _ = w.Write([]byte(`<MediaContainer totalSize="` + strconv.Itoa(total) + `">` + strings.Join(rows, "") + `</MediaContainer>`))
}

func loadServer(t *testing.T) (*world, *loadPlex, *Linker, domain.MediaServer) {
	t.Helper()
	w := newWorld(t)
	p := &loadPlex{}
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	m, err := Add(context.Background(), w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: srv.URL, Token: tok}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return w, p, &Linker{Store: w.s, Vault: w.v}, m
}

func TestLibraryIndexReadsOnlyChanges(t *testing.T) {
	_, p, l, m := loadServer(t)
	read := func() []string {
		t.Helper()
		items, err := l.plexLibrary(context.Background(), m, "1", plexMovie)
		if err != nil {
			t.Fatal(err)
		}
		var keys []string
		for _, it := range items {
			keys = append(keys, it.key+"@"+it.updatedAt)
		}
		return keys
	}
	p.set([]string{"50@100", "51@101"}, nil)
	read()
	// One changed, one added: two requests, the changes and the count.
	p.set([]string{"50@200", "51@101", "52@201"}, nil)
	if got := read(); !slices.Equal(got, []string{"50@200", "51@101", "52@201"}) {
		t.Fatalf("after a change: %v", got)
	}
	if got := p.asked(); !strings.Contains(got, "updatedAt%3E=101") || strings.Count(got, "\n") != 1 {
		t.Fatalf("asked:\n%s", got)
	}
	// One gone and one new: the new one comes back as a change, so the count
	// no longer matches and the list is read whole.
	p.set([]string{"50@200", "52@201", "53@202"}, nil)
	read()
	p.set([]string{"50@200", "52@201", "54@203"}, nil)
	if got := read(); !slices.Equal(got, []string{"50@200", "52@201", "54@203"}) {
		t.Fatalf("swap: %v", got)
	}
	// A removed item shows in the count, so the list is read whole.
	p.set([]string{"50@200"}, nil)
	if got := read(); !slices.Equal(got, []string{"50@200"}) {
		t.Fatalf("after a removal: %v", got)
	}
}

func TestWatchHistoryAddsNewPlays(t *testing.T) {
	w, p, l, _ := loadServer(t)
	watchTitles(t, w)
	watchOn(t, w, true)
	read := func() []string {
		t.Helper()
		if err := l.ReadWatchHistory(context.Background()); err != nil {
			t.Fatal(err)
		}
		return watchRows(t, w)
	}
	p.set([]string{"50@100"}, []string{"a@10000", "b@20000"})
	if got := read(); !slices.Equal(got, []string{"1/luis/movie/0x0/2"}) {
		t.Fatalf("whole read: %v", got)
	}
	// Nothing new: one history request from the overlap, no library walk.
	p.set([]string{"50@100"}, []string{"a@10000", "b@20000"})
	if got := read(); !slices.Equal(got, []string{"1/luis/movie/0x0/2"}) {
		t.Fatalf("nothing new: %v", got)
	}
	if got := p.asked(); strings.Contains(got, "\n") || !strings.Contains(got, "viewedAt%3E=16400") {
		t.Fatalf("asked:\n%s", got)
	}
	// One new play is added once, however often it is read again.
	p.set([]string{"50@100"}, []string{"a@10000", "b@20000", "c@20100"})
	read()
	if got := read(); !slices.Equal(got, []string{"1/luis/movie/0x0/3"}) {
		t.Fatalf("new play: %v", got)
	}
}

func TestBackgroundReadsTryAgain(t *testing.T) {
	_, p, l, m := loadServer(t)
	p.set(nil, nil)
	var failed sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bad := false
		failed.Do(func() { bad = true })
		if bad {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		p.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	m.URL = srv.URL
	retryWaits = []time.Duration{time.Millisecond}
	t.Cleanup(func() { retryWaits = nil })
	if _, err := l.plexSections(background(context.Background()), m); err != nil {
		t.Fatal(err)
	}
}

func TestBackgroundRequestsArePaced(t *testing.T) {
	_, p, l, m := loadServer(t)
	p.set(nil, nil)
	paceEvery = 50 * time.Millisecond
	t.Cleanup(func() { paceEvery = 0 })
	start := time.Now()
	for range 4 {
		if _, err := l.plexSections(background(context.Background()), m); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(start); took < 150*time.Millisecond {
		t.Fatalf("four requests took %v", took)
	}
}

func TestOnlyTheChangedCopyIsRefreshed(t *testing.T) {
	w := newWorld(t)
	var slot int64
	err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		var pr, lf int64
		if err := tx.QueryRow("SELECT pick_rules_id, library_folder_id FROM versions WHERE title_id = ?", w.title).Scan(&pr, &lf); err != nil {
			return err
		}
		small := &mediafiles.Version{TitleID: w.title, Label: "4K", PickRulesID: pr, LibraryFolderID: lf, FolderName: "Arrival 4K"}
		if _, err := database.Insert(tx, "versions", small, domain.System); err != nil {
			return err
		}
		it := &mediafiles.Item{TitleID: w.title, Kind: "movie", SourceIDs: map[string]string{}}
		if _, err := database.Insert(tx, "items", it, domain.System); err != nil {
			return err
		}
		s := &mediafiles.Slot{ItemID: it.ID, VersionID: small.ID, State: "in_library"}
		_, err := database.Insert(tx, "slots", s, domain.System)
		slot = s.ID
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	l := &Linker{Store: w.s, Vault: w.v}
	e := domain.Event{Kind: domain.EventRenamed, TitleID: &w.title, Data: map[string]any{"slot_ids": []int64{slot}}}
	if got, want := l.FoldersOf(context.Background(), e), []string{filepath.Join(w.lib, "Arrival 4K")}; !slices.Equal(got, want) {
		t.Fatalf("renamed: %v, want %v", got, want)
	}
	e = domain.Event{Kind: domain.EventTitleRemoved, TitleID: &w.title, Data: map[string]any{"slot_ids": []int64{slot}, "delete_files": true}}
	if got := l.FoldersOf(context.Background(), e); len(got) != 2 {
		t.Fatalf("removed: %v, want both copies", got)
	}
}

// An item Plex lost in the meantime is skipped, not the end of the pass.
func TestGoneItemSkipped(t *testing.T) {
	_, _, l, m := loadServer(t)
	l.index.Store(strconv.FormatInt(m.ID, 10)+"|1|1", &libList{})
	if _, err := l.plexLabels(context.Background(), m, "nope"); !gone(err) {
		t.Fatalf("a missing item reads as %v", err)
	}
	l.forgetIndex(m)
	if _, ok := l.index.Load(strconv.FormatInt(m.ID, 10) + "|1|1"); ok {
		t.Fatal("kept list not dropped")
	}
}
