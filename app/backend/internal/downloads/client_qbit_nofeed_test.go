package downloads

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

const noFeedHash = "c7c04066c7c04066c7c04066c7c04066c7c04066"

// noFeedQbit stands in for Decypharr and zurg: the list and the files, no
// change feed, and a single file inside a folder under its bare name.
type noFeedQbit struct {
	feed, list int
	listDown   bool
	gone       bool
	hasFeed    bool
	progress   float64
}

func (f *noFeedQbit) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/v2/sync/maindata":
		f.feed++
		if f.hasFeed {
			_, _ = w.Write([]byte(`{"rid":1,"full_update":true,"torrents":{}}`))
			return
		}
		http.NotFound(w, r)
	case "/api/v2/torrents/info":
		f.list++
		switch {
		case f.listDown:
			http.NotFound(w, r)
		case f.gone:
			_, _ = w.Write([]byte(`[]`))
		default:
			p, st := 1.0, "pausedUP"
			if f.progress > 0 {
				p, st = f.progress, "downloading"
			}
			fmt.Fprintf(w, `[{"hash":%q,"name":"Show.S01E01.WEB-GRP","category":"holyarrs","state":%q,"progress":%v,"size":10,`+
				`"save_path":"/data/holyarrs","content_path":"/data/holyarrs/Show.S01E01.WEB-GRP"}]`, noFeedHash, st, p)
		}
	case "/api/v2/torrents/files":
		_, _ = w.Write([]byte(`[{"name":"Show.S01E01.WEB-GRP.mkv","size":10,"progress":1}]`))
	default:
		http.NotFound(w, r)
	}
}

func noFeedClient(t *testing.T, f *noFeedQbit) *Qbittorrent {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return NewQbittorrent(srv.URL, srv.Client())
}

func TestQbitWithoutAChangeFeedReadsTheList(t *testing.T) {
	f := &noFeedQbit{}
	q := noFeedClient(t, f)
	var c Cursors
	for i := 0; i < 2; i++ {
		p, err := c.Poll(context.Background(), 1, 1, q)
		if err != nil {
			t.Fatalf("poll %d: %v", i, err)
		}
		if len(p.Jobs) != 1 || p.Jobs[0].ID != noFeedHash || p.Jobs[0].State != StateFinished || p.SharedSession {
			t.Fatalf("poll %d: %+v", i, p)
		}
	}
	if f.feed != 1 || f.list != 2 {
		t.Errorf("asked the feed %d times and the list %d times, want 1 and 2", f.feed, f.list)
	}
	f.gone = true
	p, err := c.Poll(context.Background(), 1, 1, q)
	if err != nil || len(p.Jobs) != 0 {
		t.Fatalf("after removal: %d jobs, %v", len(p.Jobs), err)
	}
}

// A proxy whose app is down answers 404 to everything: that must not switch a
// real qBittorrent off its change feed.
func TestQbitFeedIsKeptWhenTheListIsMissingToo(t *testing.T) {
	f := &noFeedQbit{listDown: true}
	q := noFeedClient(t, f)
	for i := 0; i < 2; i++ {
		if _, err := q.SyncMain(context.Background(), 0); !errors.Is(err, ErrNotFound) {
			t.Fatalf("read %d: %v", i, err)
		}
	}
	if f.feed != 2 {
		t.Errorf("asked the feed %d times, want 2", f.feed)
	}
}

// A stand-in's own file names are not used: once its missing feed is seen,
// Get leaves the files out, so the import reads the finished download from
// disk at its content path, as Sonarr does.
func TestQbitWithoutAChangeFeedLeavesFilesToTheDisk(t *testing.T) {
	q := noFeedClient(t, &noFeedQbit{})
	var c Cursors
	if _, err := c.Poll(context.Background(), 1, 1, q); err != nil {
		t.Fatalf("poll: %v", err)
	}
	j, err := q.Get(context.Background(), noFeedHash)
	if err != nil || len(j.Files) != 0 || j.ContentPath == "" {
		t.Fatalf("Get: files %q, content %q, %v", fileNames(j.Files), j.ContentPath, err)
	}
}

// While a stand-in still downloads, its names serve the fake-file check.
func TestQbitWithoutAChangeFeedListsFilesWhileDownloading(t *testing.T) {
	q := noFeedClient(t, &noFeedQbit{progress: 0.5})
	if _, err := q.SyncMain(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	j, err := q.Get(context.Background(), noFeedHash)
	if err != nil || len(j.Files) != 1 {
		t.Fatalf("files %q, %v", fileNames(j.Files), err)
	}
}

// A 404 is not for ever: after a while the feed is asked again, and once it
// answers it is used, so a real qBittorrent behind a proxy that once
// stumbled gets its feed back.
func TestQbitFeedIsAskedAgainLater(t *testing.T) {
	f := &noFeedQbit{}
	q := noFeedClient(t, f)
	if _, err := q.SyncMain(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	f.hasFeed = true
	if _, err := q.SyncMain(context.Background(), 0); err != nil || f.feed != 1 {
		t.Fatalf("inside the wait: feed asked %d times, %v", f.feed, err)
	}
	q.noFeedAt.Store(time.Now().Add(-noFeedRetry - time.Second).Unix())
	if _, err := q.SyncMain(context.Background(), 0); err != nil || f.feed != 2 || q.noFeedAt.Load() != 0 {
		t.Fatalf("after the wait: feed asked %d times, flag %d, %v", f.feed, q.noFeedAt.Load(), err)
	}
}

// Every shape a stand-in leaves on disk is found from the content path,
// including a folder named exactly like the one file inside it.
func TestStandInShapesReadFromDisk(t *testing.T) {
	root := t.TempDir()
	write := func(rel string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, 4096), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Show.S01E01.WEB-GRP/Show.S01E01.WEB-GRP.mkv")
	write("Movie.2026.mkv/Movie.2026.mkv")
	write("Plain.2026.mkv")
	write("Show.S02.WEB-GRP/e1.mkv")
	write("Show.S02.WEB-GRP/Subs/en.srt")
	cases := map[string][]string{
		"Show.S01E01.WEB-GRP": {"Show.S01E01.WEB-GRP/Show.S01E01.WEB-GRP.mkv"},
		"Movie.2026.mkv":      {"Movie.2026.mkv/Movie.2026.mkv"},
		"Plain.2026.mkv":      {"Plain.2026.mkv"},
		"Show.S02.WEB-GRP":    {"Show.S02.WEB-GRP/Subs/en.srt", "Show.S02.WEB-GRP/e1.mkv"},
	}
	for content, want := range cases {
		j := Job{SavePath: root, ContentPath: filepath.Join(root, content)}
		save, files := readFinished(j, nil, root)
		got := fileNames(files)
		sort.Strings(got)
		if filepath.Clean(save) != filepath.Clean(root) || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: save %q files %q, want %q", content, save, got, want)
		}
	}
}

func TestQbitWithoutAChangeFeedStillHasAStatus(t *testing.T) {
	st, err := noFeedClient(t, &noFeedQbit{}).Status(context.Background())
	if err != nil || !st.Paused {
		t.Fatalf("status %+v, %v", st, err)
	}
}

// Real qBittorrent keeps its own file names, and Get adds no feed read that
// would reset the background reader's cursor.
func TestQbitWithAChangeFeedKeepsItsFileNames(t *testing.T) {
	feed := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/sync/maindata":
			feed++
			_, _ = w.Write([]byte(`{"rid":1,"full_update":true,"torrents":{}}`))
		case "/api/v2/torrents/info":
			fmt.Fprintf(w, `[{"hash":%q,"save_path":"/d","content_path":"/d/a.mkv.!qB"}]`, noFeedHash)
		case "/api/v2/torrents/files":
			_, _ = w.Write([]byte(`[{"name":"a.mkv"}]`))
		}
	}))
	defer srv.Close()
	q := NewQbittorrent(srv.URL, srv.Client())
	if _, err := q.SyncMain(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	j, err := q.Get(context.Background(), noFeedHash)
	if err != nil || len(j.Files) != 1 || j.Files[0].Name != "a.mkv" {
		t.Fatalf("files %q, %v", fileNames(j.Files), err)
	}
	if feed != 1 {
		t.Errorf("asked the feed %d times, want 1", feed)
	}
}

// The background read of a stand-in succeeds, so the Downloader is never
// marked unreachable and put in back-off (which steered new grabs away from
// it) on every poll.
func TestStandInReadKeepsTheDownloaderHealthy(t *testing.T) {
	r := newRig(t)
	q := noFeedClient(t, &noFeedQbit{})
	r.m.Engine = func(domain.Downloader) (Engine, error) { return q, nil }
	if err := r.db.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloaders SET adapter = 'qbittorrent' WHERE id = ?", r.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		ds, err := database.Select[domain.Downloader](context.Background(), r.db.Read(), "downloaders", "id = ?", r.dlID)
		if err != nil || len(ds) != 1 {
			t.Fatalf("downloader: %v", err)
		}
		if err := r.s.read(context.Background(), ds[0]); err != nil {
			t.Fatalf("read %d: %v", i, err)
		}
	}
	var state string
	var fails int
	if err := r.db.Read().QueryRow("SELECT state, fail_count FROM downloaders WHERE id = ?", r.dlID).Scan(&state, &fails); err != nil {
		t.Fatal(err)
	}
	if state != "ok" || fails != 0 {
		t.Fatalf("downloader %s with %d fails, want ok and 0", state, fails)
	}
	if items := r.s.Store.Current(r.dlID).Items; len(items) != 1 {
		t.Fatalf("%d items seen, want 1", len(items))
	}
}
