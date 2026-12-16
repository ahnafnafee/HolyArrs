package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

var (
	twinA = strings.Repeat("a", 40)
	twinB = strings.Repeat("b", 40)
	twinC = strings.Repeat("c", 40)
)

type failList struct{ *seedEngine }

func (failList) List(context.Context, string) ([]Job, error) { return nil, errors.New("down") }

func TestSharedKeep(t *testing.T) {
	m := &Manager{}
	dr := domain.Downloader{Name: "Q", Protocol: "torrent"}
	ctx := context.Background()
	ask := func(jobs []Job, ids ...string) map[string]string {
		return m.sharedKeep(ctx, seedEngineAll{&seedEngine{jobs: jobs}}, dr, ids)
	}
	twin := []Job{{ID: twinA, ContentPath: "/dl/Show"}, {ID: twinB, ContentPath: "/dl/Show/"}}
	if got := ask(twin, twinA); !strings.Contains(got[twinA], "another torrent") {
		t.Fatalf("twin: %v", got)
	}
	if got := ask(twin, twinA, twinB); len(got) != 0 {
		t.Fatalf("whole group: %v", got)
	}
	win := []Job{{ID: twinA, ContentPath: `C:\dl\Show\`}, {ID: twinB, ContentPath: `c:/DL/show/ep.mkv`}}
	if got := ask(win, twinA); got[twinA] == "" {
		t.Fatal("windows case, slash and trailing separator not seen")
	}
	linux := []Job{{ID: twinA, ContentPath: "/dl/Show"}, {ID: twinB, ContentPath: "/dl/show"}}
	if got := ask(linux, twinA); len(got) != 0 {
		t.Fatalf("linux case joined: %v", got)
	}
	sib := []Job{{ID: twinA, ContentPath: "/dl/Show"}, {ID: twinB, ContentPath: "/dl/Showtime"}}
	if got := ask(sib, twinA); len(got) != 0 {
		t.Fatalf("sibling joined: %v", got)
	}
	// A hybrid torrent listed twice, once by each hash, is one torrent.
	hybrid := []Job{{ID: twinA, AltID: twinC, ContentPath: "/dl/Show"}, {ID: twinC, ContentPath: "/dl/Show"}}
	if got := ask(hybrid, twinA); len(got) != 0 {
		t.Fatalf("hybrid counted as twin: %v", got)
	}
	if got := ask(hybrid, twinC); len(got) != 0 {
		t.Fatalf("hybrid by alt id: %v", got)
	}
	// Listing fails: the files stay.
	if got := m.sharedKeep(ctx, failList{&seedEngine{}}, dr, []string{twinA}); got[twinA] != cantCheckShared {
		t.Fatalf("list error: %v", got)
	}
	// Usenet is never shared.
	if got := m.sharedKeep(ctx, failList{&seedEngine{}}, domain.Downloader{Protocol: "usenet"}, []string{twinA}); len(got) != 0 {
		t.Fatalf("usenet: %v", got)
	}
}

func TestSharedKeepSnapshot(t *testing.T) {
	ctx := context.Background()
	dr := domain.Downloader{ID: 1, Name: "Q", Protocol: "torrent"}
	eng := &seedEngine{jobs: []Job{{ID: twinA, ContentPath: "/dl/Show"}}}
	src := &fakeSource{view: SyncView{Items: map[string]Job{twinA: {ID: twinA, ContentPath: "/dl/Show"}, twinB: {ID: twinB, ContentPath: "/dl/Show"}}, Complete: true, Fresh: true}}
	m := &Manager{Sync: src}
	if got := m.sharedKeep(ctx, seedEngineAll{eng}, dr, []string{twinA}); got[twinA] == "" || eng.listed != 0 {
		t.Fatalf("fresh snapshot not used: %v, listed %d", got, eng.listed)
	}
	// A stale snapshot is not trusted: the client is listed.
	src.view.Fresh = false
	if got := m.sharedKeep(ctx, seedEngineAll{eng}, dr, []string{twinA}); len(got) != 0 || eng.listed == 0 {
		t.Fatalf("stale snapshot used: %v, listed %d", got, eng.listed)
	}
}

func TestGuardKeepsSharedFiles(t *testing.T) {
	eng := &seedEngine{jobs: []Job{{ID: twinA, ContentPath: "/dl/Show"}, {ID: twinB, ContentPath: "/dl/Show"}}}
	m := &Manager{}
	dr := domain.Downloader{Name: "Q", Protocol: "torrent"}
	g := &guardedEngine{Engine: seedEngineAll{eng}, begin: func(context.Context, outbound.Target) (*outbound.Operation, error) { return nil, nil }}
	g.keep = func(ctx context.Context, id string) string { return m.sharedKeep(ctx, g, dr, []string{id})[id] }
	if err := g.Remove(context.Background(), twinA, true); err != nil {
		t.Fatal(err)
	}
	if len(eng.removed) != 1 || eng.removed[0] != twinA+"|keep" {
		t.Fatalf("removed %v", eng.removed)
	}
}

// twinWorld is a grabbed download whose torrent has a cross-seed twin.
func twinWorld(t *testing.T) (*world, *Manager, int64, *seedEngine) {
	t.Helper()
	w, m := setup(t)
	id := grabbed(t, w, m)
	if err := execSQL(w, `UPDATE downloaders SET writable = 1`); err != nil {
		t.Fatal(err)
	}
	eng := &seedEngine{jobs: []Job{{ID: hash, Category: "holyarrs", ContentPath: "/data/x/Dune", State: StateDownloading}, {ID: twinB, Category: "other", ContentPath: "/data/x/Dune"}}}
	m.Engine = func(domain.Downloader) (Engine, error) { return seedEngineAll{eng}, nil }
	m.Forget(w.download(t, id).DownloaderID)
	return w, m, id, eng
}

func TestRemoveActiveKeepsTwinFiles(t *testing.T) {
	w, m, id, eng := twinWorld(t)
	if err := m.Remove(context.Background(), id, RemoveChoice{DeleteFiles: true}, domain.System, ""); err != nil {
		t.Fatal(err)
	}
	if len(eng.removed) != 1 || eng.removed[0] != hash+"|keep" {
		t.Fatalf("removed %v", eng.removed)
	}
	if countEvents(t, w, "download_removed", id) != 1 {
		t.Fatal("no History entry")
	}
}

func TestRemovalRetryRechecksTwin(t *testing.T) {
	w, m, id, eng := twinWorld(t)
	d := w.download(t, id)
	m.retryRemoval(context.Background(), pendingRemoval{id: id, downloader: d.DownloaderID, external: hash, pending: 1}, true)
	if len(eng.removed) != 1 || eng.removed[0] != hash+"|keep" {
		t.Fatalf("removed %v", eng.removed)
	}
}

func TestFailedAutoRemoveKeepsTwinFiles(t *testing.T) {
	w, m, id, eng := twinWorld(t)
	d := w.download(t, id)
	next := d
	reason := "the download stopped"
	next.State, next.StateReason = "failed", &reason
	m.failed(context.Background(), w.downloader(t, d.DownloaderID), d, next, m.settings(context.Background()), domain.System)
	if len(eng.removed) != 1 || eng.removed[0] != hash+"|keep" {
		t.Fatalf("removed %v", eng.removed)
	}
}

// twinQB is a qBittorrent with three torrents, two sharing one folder.
func twinQB(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var mu sync.Mutex
	deleted := []string{}
	list := fmt.Sprintf(`[{"hash":"%s","name":"Dune","category":"linux","content_path":"C:\\dl\\Dune","save_path":"C:\\dl","state":"uploading","progress":1},`+
		`{"hash":"%s","name":"Dune","category":"linux","content_path":"c:/DL/dune/","save_path":"c:/DL","state":"uploading","progress":1},`+
		`{"hash":"%s","name":"Other","category":"linux","content_path":"C:\\dl\\Other","save_path":"C:\\dl","state":"uploading","progress":1}]`, twinA, twinB, twinC)
	qb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		switch strings.TrimPrefix(r.URL.Path, "/api/v2/") {
		case "torrents/info":
			if r.Form.Get("category") != "" {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			_, _ = w.Write([]byte(list))
		case "app/webapiVersion":
			_, _ = w.Write([]byte("2.15.1"))
		case "torrents/delete":
			mu.Lock()
			deleted = append(deleted, r.PostForm.Get("hashes")+"|"+r.PostForm.Get("deleteFiles"))
			mu.Unlock()
		}
	}))
	t.Cleanup(qb.Close)
	return qb, &deleted
}

func TestRemoveRoutesKeepTwinFiles(t *testing.T) {
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	qb, deleted := twinQB(t)
	pointQB(t, x, qb.URL)
	var id int64
	_ = x.s.Read().QueryRow("SELECT id FROM downloaders LIMIT 1").Scan(&id)
	bulk := fmt.Sprintf("%s/api/v1/downloaders/%d/bulk", x.srv.URL, id)
	var out struct {
		FilesKept []FilesKept `json:"files_kept"`
	}
	// Single remove of one twin keeps the files.
	if err := json.Unmarshal(do(t, "POST", fmt.Sprintf("%s/api/v1/downloaders/%d/items/%s/remove", x.srv.URL, id, twinA), `{"delete_files":true}`, 200), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.FilesKept) != 1 || out.FilesKept[0].ID != twinA || strings.Join(*deleted, ",") != twinA+"|false" {
		t.Fatalf("single: kept %v, deleted %v", out.FilesKept, *deleted)
	}
	// Bulk: a twin and an unshared torrent; only the twin keeps its files.
	*deleted = nil
	out.FilesKept = nil
	if err := json.Unmarshal(do(t, "POST", bulk, `{"action":"remove","delete_files":true,"hashes":["`+twinB+`","`+twinC+`"]}`, 200), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.FilesKept) != 1 || out.FilesKept[0].ID != twinB || strings.Join(*deleted, ",") != twinC+"|true,"+twinB+"|false" {
		t.Fatalf("bulk: kept %v, deleted %v", out.FilesKept, *deleted)
	}
	// The whole group in one request loses its files.
	*deleted = nil
	out.FilesKept = nil
	if err := json.Unmarshal(do(t, "POST", bulk, `{"action":"remove","delete_files":true,"hashes":["`+twinA+`","`+twinB+`"]}`, 200), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.FilesKept) != 0 || strings.Join(*deleted, ",") != twinA+"|"+twinB+"|true" {
		t.Fatalf("group: kept %v, deleted %v", out.FilesKept, *deleted)
	}
}
