package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// countedStats is a Handlers whose Library Stats builds are counted.
func countedStats(t *testing.T) (*Handlers, *database.Store, *int) {
	t.Helper()
	s, _ := openTest(t, database.Options{})
	h := &Handlers{Deps: Deps{Store: s}}
	builds := 0
	h.stats.build = func(ctx context.Context, s *database.Store, shown func(string) bool) (LibraryStats, error) {
		builds++
		return LibraryStatsOf(ctx, s, shown)
	}
	return h, s, &builds
}

func getStats(t *testing.T, h *Handlers, etag string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/library/stats", nil)
	if etag != "" {
		r.Header.Set("If-None-Match", etag)
	}
	w := httptest.NewRecorder()
	h.libraryStats(w, r)
	return w
}

func TestLibraryStatsKeptUntilAWrite(t *testing.T) {
	h, s, builds := countedStats(t)
	statsFile(t, s, "movie", "Dune", Quality{}, map[string]any{"inspection_status": "complete", "video_codec": "hevc"})
	first := getStats(t, h, "")
	if first.Code != http.StatusOK || *builds != 1 {
		t.Fatalf("first: %d, %d builds", first.Code, *builds)
	}
	second := getStats(t, h, "")
	if second.Code != http.StatusOK || *builds != 1 || second.Body.String() != first.Body.String() {
		t.Fatalf("second call counted the files again: %d builds", *builds)
	}
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	if again := getStats(t, h, etag); again.Code != http.StatusNotModified || *builds != 1 {
		t.Fatalf("revisit: %d, %d builds", again.Code, *builds)
	}

	// Queue bookkeeping alone leaves every counted table as it was.
	if err := s.WriteBookkeeping(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO jobs (created_at,created_by,updated_at,updated_by,kind,run_after,asked_by)
			VALUES ('2026-01-01','{}','2026-01-01','{}','fixture','2026-01-01','{}')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if getStats(t, h, ""); *builds != 1 {
		t.Fatalf("a queued job counted the files again: %d builds", *builds)
	}

	statsFile(t, s, "movie", "Heat", Quality{}, map[string]any{})
	third := getStats(t, h, etag)
	if third.Code != http.StatusOK || *builds != 2 {
		t.Fatalf("after a new file: %d, %d builds", third.Code, *builds)
	}
	var st LibraryStats
	if err := json.Unmarshal(third.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if got := kindOf(t, st, "movies"); got.Files != 2 {
		t.Fatalf("kept the old reply: %+v", got)
	}
}

// A write to a table the count does not read, here a Downloader's
// checked_at, leaves the kept reply in place.
func TestLibraryStatsOtherTableWriteKeepsReply(t *testing.T) {
	h, s, builds := countedStats(t)
	write := func(q string) {
		t.Helper()
		if err := s.Write(t.Context(), func(tx *sql.Tx) error { _, err := tx.Exec(q); return err }); err != nil {
			t.Fatal(err)
		}
	}
	statsFile(t, s, "movie", "Dune", Quality{}, map[string]any{})
	write(`INSERT INTO downloaders (id, created_at, created_by, updated_at, updated_by, name, adapter, protocol, url)
		VALUES (7, 'a', '{}', 'a', '{}', 'qb', 'qbittorrent', 'torrent', 'http://x')`)
	if _, err := h.keptLibraryStats(t.Context()); err != nil || *builds != 1 {
		t.Fatalf("first: %d builds, %v", *builds, err)
	}
	write(`UPDATE downloaders SET checked_at = '2026-01-01T00:01:00Z' WHERE id = 7`)
	if _, err := h.keptLibraryStats(t.Context()); err != nil || *builds != 1 {
		t.Fatalf("a downloaders.checked_at write counted the files again: %d builds, %v", *builds, err)
	}
}

// heldStats is countedStats with each count held until release closes; started
// gets a value as a count begins and waiting as a caller starts to wait.
func heldStats(t *testing.T) (h *Handlers, s *database.Store, builds *int, started, waiting, release chan struct{}) {
	t.Helper()
	h, s, builds = countedStats(t)
	statsFile(t, s, "movie", "Dune", Quality{}, map[string]any{})
	count := h.stats.build
	started, waiting, release = make(chan struct{}, 4), make(chan struct{}, 4), make(chan struct{})
	var mu sync.Mutex
	h.stats.build = func(ctx context.Context, s *database.Store, shown func(string) bool) (LibraryStats, error) {
		started <- struct{}{}
		<-release
		mu.Lock()
		defer mu.Unlock()
		return count(ctx, s, shown)
	}
	h.stats.waiting = func() { waiting <- struct{}{} }
	return
}

// waitFor reads n values from waiting, and fails if another count starts first.
func waitFor(t *testing.T, n int, started, waiting, release chan struct{}, wg *sync.WaitGroup) {
	t.Helper()
	for range n {
		select {
		case <-waiting:
		case <-started:
			close(release)
			wg.Wait()
			t.Fatal("a caller counted the files while a count was running")
		case <-time.After(10 * time.Second):
			close(release)
			wg.Wait()
			t.Fatal("a caller did not wait for the count in progress")
		}
	}
}

// begun waits for a count to start.
func begun(t *testing.T, started chan struct{}) {
	t.Helper()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("no count started")
	}
}

// Callers that ask while the same count runs wait for it rather than count
// the files again.
func TestLibraryStatsSharesACountInProgress(t *testing.T) {
	h, _, builds, started, waiting, release := heldStats(t)
	var wg sync.WaitGroup
	ask := func() {
		wg.Go(func() {
			if _, err := h.keptLibraryStats(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	ask()
	begun(t, started)
	ask()
	ask()
	waitFor(t, 2, started, waiting, release, &wg)
	close(release)
	wg.Wait()
	if *builds != 1 {
		t.Fatalf("callers counted the files %d times", *builds)
	}
}

// When a write to a counted table lands during a count, the count keeps
// nothing, but the callers that waited for it still take its reply rather
// than count the files again one after another.
func TestLibraryStatsWaitersTakeAnOvertakenCount(t *testing.T) {
	h, s, builds, started, waiting, release := heldStats(t)
	var wg sync.WaitGroup
	replies := make([]LibraryStats, 3)
	ask := func(i int) {
		wg.Go(func() {
			st, err := h.keptLibraryStats(t.Context())
			if err != nil {
				t.Error(err)
			}
			replies[i] = st
		})
	}
	ask(0)
	begun(t, started)
	ask(1)
	ask(2)
	waitFor(t, 2, started, waiting, release, &wg)
	statsFile(t, s, "movie", "Heat", Quality{}, map[string]any{})
	close(release)
	wg.Wait()
	if *builds != 1 || !reflect.DeepEqual(replies[1], replies[0]) || !reflect.DeepEqual(replies[2], replies[0]) {
		t.Fatalf("after a write overtook the count, callers counted the files %d times", *builds)
	}
	if st, err := h.keptLibraryStats(t.Context()); err != nil || *builds != 2 || kindOf(t, st, "movies").Files != 2 {
		t.Fatalf("the next call after the write: %d builds, %v", *builds, err)
	}
}

// A count that fails gives its error to the callers waiting for it rather
// than each of them counting again.
func TestLibraryStatsWaitersShareAFailedCount(t *testing.T) {
	h, s, _ := countedStats(t)
	statsFile(t, s, "movie", "Dune", Quality{}, map[string]any{})
	started, waiting, release := make(chan struct{}, 4), make(chan struct{}, 4), make(chan struct{})
	failed := errors.New("the disk is gone")
	builds := 0
	h.stats.build = func(context.Context, *database.Store, func(string) bool) (LibraryStats, error) {
		builds++
		started <- struct{}{}
		<-release
		return LibraryStats{}, failed
	}
	h.stats.waiting = func() { waiting <- struct{}{} }
	var wg sync.WaitGroup
	errs := make([]error, 3)
	ask := func(i int) {
		wg.Go(func() {
			_, errs[i] = h.keptLibraryStats(t.Context())
		})
	}
	ask(0)
	begun(t, started)
	ask(1)
	ask(2)
	waitFor(t, 2, started, waiting, release, &wg)
	close(release)
	wg.Wait()
	for i, err := range errs {
		if !errors.Is(err, failed) {
			t.Errorf("caller %d got %v", i, err)
		}
	}
	if builds != 1 {
		t.Fatalf("the failed count ran %d times", builds)
	}
}

// A caller whose request ends while it waits returns at once, and the count
// goes on for the caller that started it.
func TestLibraryStatsWaiterLeavesWhenItsRequestEnds(t *testing.T) {
	h, _, builds, started, waiting, release := heldStats(t)
	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := h.keptLibraryStats(t.Context()); err != nil {
			t.Error(err)
		}
	})
	begun(t, started)
	ctx, cancel := context.WithCancel(t.Context())
	left := make(chan error, 1)
	go func() {
		_, err := h.keptLibraryStats(ctx)
		left <- err
	}()
	waitFor(t, 1, started, waiting, release, &wg)
	cancel()
	select {
	case err := <-left:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the caller that left got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("the caller kept waiting after its request ended")
	}
	close(release)
	wg.Wait()
	if *builds != 1 {
		t.Fatalf("%d builds", *builds)
	}
}

// When the caller counting leaves, a caller waiting for it counts the files
// itself rather than taking an empty reply.
func TestLibraryStatsWaiterCountsWhenTheCounterLeaves(t *testing.T) {
	h, s, builds := countedStats(t)
	statsFile(t, s, "movie", "Dune", Quality{}, map[string]any{})
	count := h.stats.build
	started, waiting := make(chan struct{}, 1), make(chan struct{}, 1)
	first := true
	h.stats.build = func(ctx context.Context, s *database.Store, shown func(string) bool) (LibraryStats, error) {
		if first {
			first = false
			started <- struct{}{}
			<-ctx.Done()
			return LibraryStats{}, ctx.Err()
		}
		return count(ctx, s, shown)
	}
	h.stats.waiting = func() { waiting <- struct{}{} }
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	counter := make(chan error, 1)
	go func() {
		_, err := h.keptLibraryStats(ctx)
		counter <- err
	}()
	begun(t, started)
	waiter := make(chan LibraryStats, 1)
	go func() {
		st, err := h.keptLibraryStats(t.Context())
		if err != nil {
			t.Error(err)
		}
		waiter <- st
	}()
	select {
	case <-waiting:
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("the second caller did not wait for the count in progress")
	}
	cancel()
	if err := <-counter; !errors.Is(err, context.Canceled) {
		t.Fatalf("the caller that left got %v", err)
	}
	if st := <-waiter; *builds != 1 || kindOf(t, st, "movies").Files != 1 {
		t.Fatalf("the waiter: %d builds, %+v", *builds, st)
	}
}

// A waiter whose counter leaves after a write asks again at the new revision,
// so it takes the newer count already running rather than counting a third time.
func TestLibraryStatsWaiterJoinsANewerCountWhenTheCounterLeaves(t *testing.T) {
	h, s, builds := countedStats(t)
	statsFile(t, s, "movie", "Dune", Quality{}, map[string]any{})
	count := h.stats.build
	started, waiting, release := make(chan struct{}, 4), make(chan struct{}, 4), make(chan struct{})
	var calls atomic.Int32
	h.stats.build = func(ctx context.Context, s *database.Store, shown func(string) bool) (LibraryStats, error) {
		first := calls.Add(1) == 1
		started <- struct{}{}
		if first {
			<-ctx.Done()
			return LibraryStats{}, ctx.Err()
		}
		<-release
		return count(ctx, s, shown)
	}
	h.stats.waiting = func() { waiting <- struct{}{} }
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	leaver := make(chan error, 1)
	go func() {
		_, err := h.keptLibraryStats(ctx)
		leaver <- err
	}()
	begun(t, started)
	var wg sync.WaitGroup
	var got LibraryStats
	wg.Go(func() {
		var err error
		if got, err = h.keptLibraryStats(t.Context()); err != nil {
			t.Error(err)
		}
	})
	waitFor(t, 1, started, waiting, release, &wg)
	statsFile(t, s, "movie", "Heat", Quality{}, map[string]any{})
	wg.Go(func() {
		if _, err := h.keptLibraryStats(t.Context()); err != nil {
			t.Error(err)
		}
	})
	begun(t, started)
	cancel()
	if err := <-leaver; !errors.Is(err, context.Canceled) {
		t.Fatalf("the caller that left got %v", err)
	}
	waitFor(t, 1, started, waiting, release, &wg)
	close(release)
	wg.Wait()
	if *builds != 1 || kindOf(t, got, "movies").Files != 2 {
		t.Fatalf("the waiter: %d builds, %+v", *builds, got)
	}
}

// Every change that moves a count builds the reply again, including one made
// through the bookkeeping lane and one that only turns a part off.
func TestLibraryStatsKeptReplyFollowsEveryChange(t *testing.T) {
	exec := func(q string) func(*testing.T, *database.Store, *Handlers) {
		return func(t *testing.T, s *database.Store, _ *Handlers) {
			if err := s.Write(t.Context(), func(tx *sql.Tx) error { _, err := tx.Exec(q); return err }); err != nil {
				t.Fatal(err)
			}
		}
	}
	cases := map[string]func(*testing.T, *database.Store, *Handlers){
		"file added": func(t *testing.T, s *database.Store, _ *Handlers) {
			statsFile(t, s, "movie", "Heat", Quality{}, map[string]any{})
		},
		"file gone":         exec(`UPDATE files SET state = 'missing'`),
		"file replaced":     exec(`UPDATE files SET state = 'replaced'`),
		"file size changed": exec(`UPDATE files SET size = 900`),
		"file deleted":      exec(`DELETE FROM slots; DELETE FROM files`),
		"slot let go":       exec(`UPDATE slots SET file_id = NULL`),
		"media facts read":  exec(`UPDATE files SET media_info = json_set(media_info, '$.video_codec', 'av1')`),
		"quality changed":   exec(`UPDATE files SET quality = json_set(quality, '$.source', 'mp3')`),
		"title kind":        exec(`UPDATE titles SET kind = 'show'`),
		"title removed":     exec(`UPDATE titles SET state = 'removed'`),
		"version moved": exec(`UPDATE versions SET label = 'Moved', title_id = (SELECT id FROM titles WHERE kind = 'artist')
			WHERE title_id = (SELECT id FROM titles WHERE kind = 'movie')`),
		"facts through bookkeeping": func(t *testing.T, s *database.Store, _ *Handlers) {
			if err := s.WriteBookkeeping(t.Context(), func(tx *sql.Tx) error {
				_, err := tx.Exec(`UPDATE files SET media_info = json_set(media_info, '$.resolution', '720p')`)
				return err
			}); err != nil {
				t.Fatal(err)
			}
		},
		"part turned off": func(_ *testing.T, _ *database.Store, h *Handlers) {
			h.KindShown = func(kind string) bool { return kind != "movie" }
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			h, s, builds := countedStats(t)
			statsFile(t, s, "movie", "Dune", Quality{}, map[string]any{"inspection_status": "complete", "video_codec": "hevc", "resolution": "1080p"})
			statsFile(t, s, "artist", "Bjork", Quality{Source: "flac"}, map[string]any{})
			before, err := h.keptLibraryStats(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := h.keptLibraryStats(t.Context()); err != nil || *builds != 1 {
				t.Fatalf("not kept: %d builds, %v", *builds, err)
			}
			change(t, s, h)
			got, err := h.keptLibraryStats(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			want, err := LibraryStatsOf(t.Context(), s, h.KindShown)
			if err != nil {
				t.Fatal(err)
			}
			if *builds != 2 || !reflect.DeepEqual(got, want) || reflect.DeepEqual(got, before) {
				t.Fatalf("%d builds\ngot  %+v\nwant %+v", *builds, got, want)
			}
		})
	}
}

// A count that a write overtook keeps nothing, so it cannot replace the
// reply a newer call kept after that write.
func TestLibraryStatsOvertakenCountKeepsNothing(t *testing.T) {
	h, s, builds := countedStats(t)
	statsFile(t, s, "movie", "Dune", Quality{}, map[string]any{})
	count := h.stats.build
	h.stats.build = func(ctx context.Context, s *database.Store, shown func(string) bool) (LibraryStats, error) {
		st, err := count(ctx, s, shown)
		if *builds == 1 {
			statsFile(t, s, "movie", "Heat", Quality{}, map[string]any{})
			if _, err := h.keptLibraryStats(ctx); err != nil {
				t.Fatal(err)
			}
		}
		return st, err
	}
	if _, err := h.keptLibraryStats(t.Context()); err != nil {
		t.Fatal(err)
	}
	st, err := h.keptLibraryStats(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if *builds != 2 || kindOf(t, st, "movies").Files != 2 {
		t.Fatalf("the overtaken count replaced the newer reply: %d builds, %+v", *builds, st)
	}
}

// With no revision to key on (no main database, or a commit in flight)
// nothing is kept.
func TestLibraryStatsNotKeptWithoutARevision(t *testing.T) {
	builds := 0
	h := &Handlers{}
	h.stats.build = func(context.Context, *database.Store, func(string) bool) (LibraryStats, error) {
		builds++
		return LibraryStats{Kinds: []LibraryKindStats{}}, nil
	}
	for range 2 {
		if _, err := h.keptLibraryStats(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if builds != 2 {
		t.Fatalf("kept a reply with no revision: %d builds", builds)
	}
}
