//go:build holyripperr

package downloads

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

func TestBuiltInEngineTransfers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var fixture struct {
		API, Access, Hash, Direct string
		Torrent                   []byte
		Folders                   struct{ Torrent, Usenet, Direct, Soulseek string }
	}
	data, err := os.ReadFile(os.Getenv("HOLYRIPPERR_TEST_INPUT"))
	if err != nil || json.Unmarshal(data, &fixture) != nil || fixture.Access == "" {
		t.Fatal("launch from the downloader wiring verifier")
	}
	for _, addr := range []string{fixture.API, fixture.Direct} {
		u, err := url.Parse(addr)
		if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil {
			t.Fatal("expected isolated loopback fixture")
		}
	}
	root := t.TempDir()
	key := make([]byte, secrets.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	store, err := database.Open(root, database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	vault, err := secrets.Open(ctx, store, key)
	if err != nil {
		t.Fatal(err)
	}
	local := true
	type run struct {
		kind, category, folder, file, want string
		request                            AddRequest
		saved                              domain.Downloader
	}
	cases := []run{
		{kind: AdapterBuiltInDirect, category: "proof", folder: fixture.Folders.Direct, file: "direct.bin", want: "direct smoke bytes", request: AddRequest{URL: fixture.Direct}},
		{kind: AdapterBuiltInTorrent, category: "proof", folder: fixture.Folders.Torrent, file: "smoke.bin", want: "torrent smoke bytes", request: AddRequest{File: fixture.Torrent, InfoHash: fixture.Hash}},
		{kind: AdapterBuiltInUsenet, category: "*", folder: fixture.Folders.Usenet, file: "smoke.bin", want: "usenet smoke bytes", request: AddRequest{File: []byte(`<nzb><file subject="smoke"><segments><segment bytes="18" number="1">smoke@fixture</segment></segments></file></nzb>`), Name: "smoke"}},
		{kind: AdapterBuiltInSoulseek, category: "music", folder: fixture.Folders.Soulseek, file: "peer.bin", want: "soulseek smoke bytes"},
	}
	for i := range cases {
		c := &cases[i]
		input := Input{Name: c.kind, Adapter: c.kind, URL: fixture.API, Secret: fixture.Access, Category: &c.category, AllowLocal: &local}
		c.saved, err = Add(ctx, store, vault, input, domain.System)
		if err != nil {
			t.Fatalf("%s save: %v", c.kind, err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = database.Open(root, database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	vault, err = secrets.Open(ctx, store, key)
	if err != nil {
		t.Fatal(err)
	}
	manager := &Manager{Store: store, FromVault: vault.Get}
	for _, c := range cases {
		t.Run(c.kind, func(t *testing.T) {
			var row domain.Downloader
			if err := database.Get(ctx, store.Read(), "downloaders", c.saved.ID, &row); err != nil {
				t.Fatal(err)
			}
			client, err := manager.EngineFor(ctx, row)
			if err != nil {
				t.Fatal(err)
			}
			if h, err := client.Health(ctx); err != nil || h.Version == "" {
				t.Fatalf("health: %v", err)
			}
			for attempt := 0; attempt < 2; attempt++ {
				var id string
				var submitErr error
				if peer, ok := client.(*BuiltInSoulseek); ok {
					if _, err := peer.Add(ctx, AddRequest{URL: fixture.Direct}); !errors.Is(err, ErrNotSupported) {
						t.Fatal("peer intake accepted a URL")
					}
					results, err := peer.SearchFiles(ctx, "peer.bin")
					if err != nil || len(results) != 1 || results[0].Size != int64(len(c.want)) {
						t.Fatalf("search: %v, matches %d", err, len(results))
					}
					id, submitErr = peer.AddFile(ctx, results[0])
				} else {
					c.request.Category = c.category
					id, submitErr = client.Add(ctx, c.request)
				}
				if submitErr != nil || id == "" {
					t.Fatalf("submit %d: %v", attempt, submitErr)
				}
				deadline := time.Now().Add(12 * time.Second)
				for {
					current, readErr := client.Get(ctx, id)
					if readErr == nil && current.ID == id && current.Progress == 1 && current.State == StateFinished {
						break
					}
					if time.Now().After(deadline) || current.State == StateFailed {
						t.Fatalf("incomplete: %s, %v, %.2f", current.State, readErr, current.Progress)
					}
					time.Sleep(60 * time.Millisecond)
				}
				if jobs, err := client.List(ctx, c.category); err != nil || len(jobs) != 1 || jobs[0].ID != id {
					t.Fatalf("saved client returned %d rows: %v", len(jobs), err)
				}
				var published []string
				err = filepath.WalkDir(c.folder, func(p string, d fs.DirEntry, e error) error {
					if e != nil {
						return e
					}
					if d.Name() != c.file || !d.Type().IsRegular() {
						return nil
					}
					raw, e := os.ReadFile(p)
					if e != nil || !bytes.Equal(raw, []byte(c.want)) {
						return errors.New("wrong transferred payload")
					}
					published = append(published, p)
					return nil
				})
				if err != nil || len(published) == 0 {
					t.Fatalf("disk: %v, copies %d", err, len(published))
				}
				if err := client.Remove(ctx, id, false); err != nil {
					t.Fatalf("remove: %v", err)
				}
				if _, err := client.Get(ctx, id); !errors.Is(err, ErrNotFound) {
					t.Fatalf("removed job still visible: %v", err)
				}
				for _, name := range published {
					if raw, err := os.ReadFile(name); err != nil || !bytes.Equal(raw, []byte(c.want)) {
						t.Fatal("forgetting the job changed its payload")
					}
				}
			}
			var after domain.Downloader
			if err := database.Get(ctx, store.Read(), "downloaders", row.ID, &after); err != nil || after.Name != row.Name || after.Adapter != row.Adapter || after.Protocol != row.Protocol || after.URL != row.URL {
				t.Fatal("original client record changed")
			}
		})
	}
}
