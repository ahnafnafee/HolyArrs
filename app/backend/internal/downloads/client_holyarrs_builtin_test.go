package downloads

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// selectBuiltinDirect is a small JSON-RPC peer for the Built-in Direct
// adapter. It stores one real byte payload on disk so the app sees the same
// content path a running engine returns.
type selectBuiltinDirect struct {
	dir   string
	token string
	jobs  map[string]map[string]any
	next  int
}

func (f *selectBuiltinDirect) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/jsonrpc" {
		http.NotFound(w, r)
		return
	}
	raw, _ := io.ReadAll(r.Body)
	var req struct {
		ID     any    `json:"id"`
		Method string `json:"method"`
		Params []any  `json:"params"`
	}
	if json.Unmarshal(raw, &req) != nil {
		http.Error(w, "bad json", 400)
		return
	}
	result, rpcErr := f.dispatch(req.Method, req.Params)
	out := map[string]any{"jsonrpc": "2.0", "id": req.ID}
	if rpcErr != nil {
		out["error"] = map[string]any{"code": 1, "message": rpcErr.Error()}
	} else {
		out["result"] = result
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func (f *selectBuiltinDirect) dispatch(method string, params []any) (any, error) {
	if method == "system.multicall" {
		list, _ := params[0].([]any)
		out := []any{}
		for _, item := range list {
			call, _ := item.(map[string]any)
			name, _ := call["methodName"].(string)
			args, _ := call["params"].([]any)
			result, err := f.dispatch(name, args)
			if err != nil {
				out = append(out, map[string]any{"code": 1, "message": err.Error()})
			} else {
				out = append(out, []any{result})
			}
		}
		return out, nil
	}
	if len(params) > 0 {
		if tok, ok := params[0].(string); ok && strings.HasPrefix(tok, "token:") {
			if strings.TrimPrefix(tok, "token:") != f.token {
				return nil, errors.New("Unauthorized")
			}
			params = params[1:]
		}
	}
	switch method {
	case "aria2.getVersion":
		return map[string]any{"version": "1.37.0", "enabledFeatures": []string{"BitTorrent", "HTTPS"}}, nil
	case "aria2.getGlobalOption":
		return map[string]string{"dir": f.dir}, nil
	case "aria2.tellActive", "aria2.tellWaiting", "aria2.tellStopped":
		out := []any{}
		for _, job := range f.jobs {
			status, _ := job["status"].(string)
			match := method == "aria2.tellActive" && status == "active" ||
				method == "aria2.tellWaiting" && (status == "waiting" || status == "paused") ||
				method == "aria2.tellStopped" && (status == "complete" || status == "error" || status == "removed")
			if match {
				out = append(out, job)
			}
		}
		return out, nil
	case "aria2.addUri":
		list, _ := params[0].([]any)
		if len(list) == 0 {
			return nil, errors.New("missing URL")
		}
		rawURL, _ := list[0].(string)
		opts, _ := params[1].(map[string]any)
		dir, _ := opts["dir"].(string)
		if dir == "" {
			dir = f.dir
		}
		f.next++
		gid := fmt.Sprintf("%016x", 0x1000+f.next)
		name := "download.bin"
		if u, err := url.Parse(rawURL); err == nil {
			if base := path.Base(u.Path); base != "" && base != "." && base != "/" {
				name = base
			}
		}
		payload := []byte("direct built-in bytes")
		target := filepath.Join(dir, gid, name)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(target, payload, 0o644); err != nil {
			return nil, err
		}
		job := map[string]any{
			"gid": gid, "status": "complete", "dir": dir, "totalLength": fmt.Sprint(len(payload)),
			"completedLength": fmt.Sprint(len(payload)), "uploadLength": "0", "downloadSpeed": "0", "uploadSpeed": "0",
			"connections": "0", "errorCode": "0", "errorMessage": "",
			"files": []any{map[string]any{"path": target, "length": fmt.Sprint(len(payload)), "completedLength": fmt.Sprint(len(payload)), "selected": "true"}},
		}
		f.jobs[gid] = job
		return gid, nil
	case "aria2.tellStatus":
		gid, _ := params[0].(string)
		if job, ok := f.jobs[gid]; ok {
			return job, nil
		}
		return nil, fmt.Errorf("GID %s is not found", gid)
	case "aria2.forceRemove", "aria2.remove":
		gid, _ := params[0].(string)
		if _, ok := f.jobs[gid]; !ok {
			return nil, errors.New("Active Download not found")
		}
		delete(f.jobs, gid)
		return gid, nil
	case "aria2.removeDownloadResult":
		gid, _ := params[0].(string)
		delete(f.jobs, gid)
		return "OK", nil
	}
	return nil, fmt.Errorf("unsupported method %s", method)
}

func TestBuiltInDirectRemovalBoundary(t *testing.T) {
	ctx := context.Background()
	for _, scenario := range []string{"owned", "torrent", "shared", "outside", "protected", "no-library-proof", "directory"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "news")
			if scenario == "outside" {
				dir = filepath.Join(t.TempDir(), "news")
			}
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(dir, "fixture.bin")
			if scenario == "directory" {
				if err := os.Mkdir(name, 0700); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(name, []byte("sample"), 0600); err != nil {
				t.Fatal(err)
			}
			const gid = "0000000000000123"
			f := &selectBuiltinDirect{dir: root, jobs: make(map[string]map[string]any)}
			row := func(id string) map[string]any {
				return map[string]any{"gid": id, "status": "complete", "dir": dir, "completedLength": "6", "totalLength": "6",
					"files": []map[string]string{{"path": name, "selected": "true", "length": "6", "completedLength": "6"}}}
			}
			f.jobs[gid] = row(gid)
			if scenario == "torrent" {
				f.jobs[gid]["infoHash"] = strings.Repeat("a", 40)
			}
			if scenario == "shared" {
				f.jobs["0000000000000124"] = row("0000000000000124")
			}
			srv := httptest.NewServer(f)
			defer srv.Close()
			client := NewBuiltInDirect(srv.URL, "", srv.Client())
			client.Category, client.SaveRoot = "news", root
			if scenario != "no-library-proof" {
				client.Keep = func(context.Context) ([]string, error) {
					if scenario == "protected" {
						return []string{dir}, nil
					}
					return nil, nil
				}
			}
			if scenario == "torrent" {
				if _, err := client.Get(ctx, gid); !errors.Is(err, ErrNotFound) {
					t.Error("Direct lookup included a torrent")
				}
			}
			err := client.Remove(ctx, gid, true)
			_, statErr := os.Lstat(name)
			if scenario == "owned" {
				if err != nil || !errors.Is(statErr, os.ErrNotExist) || f.jobs[gid] != nil {
					t.Fatalf("owned removal: %v, stat %v", err, statErr)
				}
			} else if err == nil || statErr != nil || f.jobs[gid] == nil {
				t.Fatalf("unsafe request changed state or claimed success: %v, stat %v, retained %t", err, statErr, f.jobs[gid] != nil)
			}
		})
	}
}

func TestBuiltinClientSaveReopenAndTransfer(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	// Upgrade: a database at revision 0143 keeps its existing qBittorrent row
	// after the built-in adapter migration and can still save the new kinds.
	migrationDir := filepath.Join("..", "core", "database", "migrations", "main")
	entries, err := os.ReadDir(migrationDir)
	if err != nil {
		t.Fatal(err)
	}
	older := fstest.MapFS{}
	for _, entry := range entries {
		if entry.IsDir() || len(entry.Name()) < 4 {
			continue
		}
		var version int
		if _, err := fmt.Sscanf(entry.Name()[:4], "%d", &version); err != nil || version > 143 {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(migrationDir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		older[entry.Name()] = &fstest.MapFile{Data: raw}
	}
	legacy, err := database.Open(dir, database.Options{MainMigrations: older})
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO downloaders(created_at,created_by,updated_at,updated_by,name,adapter,protocol,url) VALUES('2026-01-01T00:00:00Z','{"kind":"user","id":1}','2026-01-01T00:00:00Z','{"kind":"user","id":1}','Existing qBittorrent','qbittorrent','torrent','http://127.0.0.1:16380')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_ = legacy.Close()

	store, err := database.Open(dir, database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	key := make([]byte, secrets.KeySize)
	for i := range key {
		key[i] = byte(i + 1)
	}
	vault, err := secrets.Open(ctx, store, key)
	if err != nil {
		t.Fatal(err)
	}
	var existing domain.Downloader
	if err := database.Get(ctx, store.Read(), "downloaders", 1, &existing); err != nil || existing.Adapter != "qbittorrent" || existing.Name != "Existing qBittorrent" {
		t.Fatalf("existing row after migration: %+v %v", existing, err)
	}

	// Picker/validation: every built-in kind needs a URL and an engine key.
	const fixtureKey = "fixture-engine-key"
	for _, adapter := range []string{AdapterBuiltInTorrent, AdapterBuiltInUsenet, AdapterBuiltInSoulseek, AdapterBuiltInDirect} {
		if _, err := Add(ctx, store, vault, Input{Name: "no-secret-" + adapter, Adapter: adapter, URL: "http://127.0.0.1:1"}, domain.System); !errors.Is(err, ErrBuiltInKey) {
			t.Fatalf("%s without secret: %v", adapter, err)
		}
		if _, err := Add(ctx, store, vault, Input{Name: "bad-url-" + adapter, Adapter: adapter, URL: "ftp://127.0.0.1/x", Secret: fixtureKey}, domain.System); !errors.Is(err, ErrURL) {
			t.Fatalf("%s bad URL: %v", adapter, err)
		}
	}

	qbitFake, qbitURL := startFake(t)
	qbitFake.user, qbitFake.pass = "admin", fixtureKey
	sabFake := &fakeSab{}
	sabURL := startSab(t, sabFake)
	directFake := &selectBuiltinDirect{dir: t.TempDir(), token: fixtureKey, jobs: map[string]map[string]any{}}
	directSrv := httptest.NewServer(directFake)
	t.Cleanup(directSrv.Close)
	soulFake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Engine-Token") != fixtureKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v0/application":
			_ = json.NewEncoder(w).Encode(map[string]any{"version": map[string]any{"current": "0.26.2.0"}, "server": map[string]any{"isConnected": true}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v0/transfers/downloads":
			_, _ = w.Write([]byte(`[{"username":"alice","directories":[{"directory":"/music","files":[{"id":"xfer-1","username":"alice","filename":"/music/song.flac","state":"Completed, Succeeded","size":21,"bytesTransferred":21,"percentComplete":100,"averageSpeed":21,"requestedAt":"2026-12-18T01:02:03Z"}]}]}]`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v0/transfers/downloads/alice/xfer-1":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(soulFake.Close)

	cats := map[string]string{
		AdapterBuiltInTorrent:  "holyarrs",
		AdapterBuiltInUsenet:   "movies",
		AdapterBuiltInSoulseek: "music",
		AdapterBuiltInDirect:   "holyarrs",
	}
	urls := map[string]string{
		AdapterBuiltInTorrent:  qbitURL,
		AdapterBuiltInUsenet:   sabURL,
		AdapterBuiltInSoulseek: soulFake.URL,
		AdapterBuiltInDirect:   directSrv.URL,
	}
	allow := true
	saved := map[string]domain.Downloader{}
	for _, adapter := range []string{AdapterBuiltInTorrent, AdapterBuiltInUsenet, AdapterBuiltInSoulseek, AdapterBuiltInDirect} {
		cat := cats[adapter]
		secret := fixtureKey
		if adapter == AdapterBuiltInUsenet {
			secret = sabKey
		}
		d, err := Add(ctx, store, vault, Input{Name: "Built-in " + adapter, Adapter: adapter, URL: urls[adapter], Secret: secret,
			Category: &cat, AllowLocal: &allow}, domain.System)
		if err != nil {
			t.Fatalf("save %s: %v", adapter, err)
		}
		if d.Protocol != map[string]string{
			AdapterBuiltInTorrent: "torrent", AdapterBuiltInUsenet: "usenet", AdapterBuiltInSoulseek: "soulseek", AdapterBuiltInDirect: "direct",
		}[adapter] {
			t.Fatalf("%s protocol %q", adapter, d.Protocol)
		}
		saved[adapter] = d
	}

	// Reopen the database and vault with empty storage, as after a restart.
	_ = store.Close()
	store, err = database.Open(dir, database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	vault, err = secrets.Open(ctx, store, key)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := database.Select[domain.Downloader](ctx, store.Read(), "downloaders", "removed = 0 ORDER BY id")
	if err != nil || len(rows) != 5 {
		t.Fatalf("reopened rows %d: %v", len(rows), err)
	}
	byAdapter := map[string]domain.Downloader{}
	for _, row := range rows {
		byAdapter[row.Adapter] = row
	}
	if byAdapter["qbittorrent"].Name != "Existing qBittorrent" {
		t.Fatalf("existing qBittorrent row changed: %+v", byAdapter["qbittorrent"])
	}
	for adapter := range cats {
		if byAdapter[adapter].Name != "Built-in "+adapter || byAdapter[adapter].URL != urls[adapter] {
			t.Fatalf("reopened %s: %+v", adapter, byAdapter[adapter])
		}
	}

	m := &Manager{Store: store, FromVault: vault.Get, SavePath: directFake.dir}
	engines := map[string]Engine{}
	for adapter, row := range byAdapter {
		if adapter == "qbittorrent" {
			continue
		}
		engine, err := m.EngineFor(ctx, row)
		if err != nil {
			t.Fatalf("engine %s: %v", adapter, err)
		}
		if h, err := engine.Health(ctx); err != nil || h.Version == "" {
			t.Fatalf("%s health %+v %v", adapter, h, err)
		}
		engines[adapter] = engine
	}

	// Torrent: submit, observe the queue row, and remove it.
	qe := engines[AdapterBuiltInTorrent].(*Qbittorrent)
	if _, err := qe.call(ctx, http.MethodGet, "app/version", nil); err != nil {
		t.Fatal(err)
	}
	if id, err := qe.Add(ctx, AddRequest{URL: "magnet:?xt=urn:btih:" + hash, Name: "Built.In.Torrent", Category: "holyarrs", InfoHash: hash}); err != nil || id != hash {
		t.Fatalf("torrent add %q %v", id, err)
	}
	qbitFake.set(hash, map[string]any{"name": "Built.In.Torrent", "category": "holyarrs", "state": "downloading", "progress": 1.0, "size": 21, "save_path": "/downloads"})
	if jobs, err := qe.List(ctx, "holyarrs"); err != nil || len(jobs) != 1 || jobs[0].ID != hash {
		t.Fatalf("torrent list %+v %v", jobs, err)
	}
	if err := qe.Remove(ctx, hash, false); err != nil {
		t.Fatal(err)
	}

	// Usenet: submit, read the queue, retry by name, and remove.
	ue := engines[AdapterBuiltInUsenet].(*Sabnzbd)
	id, err := ue.Add(ctx, AddRequest{URL: "http://lab/good.nzb", Name: "Built.In.Usenet", Category: "movies"})
	if err != nil || id != sabGood {
		t.Fatalf("usenet add %q %v", id, err)
	}
	sabFake.queue = "queue-downloading.json"
	if jobs, err := ue.List(ctx, "movies"); err != nil || len(jobs) == 0 {
		t.Fatalf("usenet list %+v %v", jobs, err)
	}
	if again, err := ue.Add(ctx, AddRequest{URL: "http://lab/good.nzb", Name: "Built.In.Usenet", Category: "movies"}); err != nil || again == "" {
		t.Fatalf("usenet retry %q %v", again, err)
	}
	if err := ue.Remove(ctx, sabBad, true); err != nil {
		t.Fatal(err)
	}

	// Soulseek: search-based submission is explicit; listed transfers can be removed.
	de := engines[AdapterBuiltInSoulseek].(*BuiltInSoulseek)
	if _, err := de.Add(ctx, AddRequest{URL: "peer", Name: "Built.In.Soulseek"}); !errors.Is(err, ErrNotSupported) {
		t.Fatalf("soulseek add error %v", err)
	}
	if jobs, err := de.List(ctx, "music"); err != nil || len(jobs) != 1 || jobs[0].State != StateFinished {
		t.Fatalf("soulseek list %+v %v", jobs, err)
	}
	if err := de.Remove(ctx, "xfer-1", false); err != nil {
		t.Fatal(err)
	}

	// Direct: submit through addUri, read the GID-keyed row, observe bytes, retry, remove.
	re := engines[AdapterBuiltInDirect].(*BuiltInDirect)
	gid, err := re.Add(ctx, AddRequest{URL: "http://127.0.0.1:19080/file.bin", Name: "file.bin", Category: "holyarrs"})
	if err != nil || len(gid) != 16 {
		t.Fatalf("direct add %q %v", gid, err)
	}
	jobs, err := re.List(ctx, "holyarrs")
	if err != nil || len(jobs) != 1 || jobs[0].ID != gid {
		t.Fatalf("direct list %+v %v", jobs, err)
	}
	payload, err := os.ReadFile(jobs[0].ContentPath)
	if err != nil || len(payload) == 0 {
		t.Fatalf("direct bytes %q %v", payload, err)
	}
	if _, err := re.Add(ctx, AddRequest{URL: "http://127.0.0.1:19080/file.bin", Category: "holyarrs"}); err != nil {
		t.Fatalf("direct retry: %v", err)
	}
	if err := re.Remove(ctx, gid, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(jobs[0].ContentPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("owned file still present: %v", err)
	}
	if _, err := re.Get(ctx, gid); !errors.Is(err, ErrNotFound) {
		t.Fatalf("direct removed get: %v", err)
	}

	// Removing transfers never deletes the app's Downloader rows.
	final, err := database.Select[domain.Downloader](ctx, store.Read(), "downloaders", "removed = 0 ORDER BY id")
	if err != nil || len(final) != 5 {
		t.Fatalf("app records after transfers: %d %v", len(final), err)
	}
	_ = sql.ErrNoRows
}
