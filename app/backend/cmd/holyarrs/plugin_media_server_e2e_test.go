package main

import (
	"context"
	"database/sql"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// TestServePluginMediaServerForBrowser starts the real router on
// HOLYARRS_PLUGIN_MS_ADDR for tests/mediaservers/plugin-media-server.spec.ts,
// with a movie and a show in the library, and runs the fake media server
// plugin (HOLYARRS_PLUGIN_MS_FAKE, a Node program) the way the Plugin Engine
// runs a plugin: its own token in HOLYARRS_PLUGIN_TOKEN, and when it exits
// its hooks are dropped and its token revoked. Plugins only run on Linux, so
// this test program stands in for the Engine; skipped in an ordinary go test
// run.
func TestServePluginMediaServerForBrowser(t *testing.T) {
	addr, fake := os.Getenv("HOLYARRS_PLUGIN_MS_ADDR"), os.Getenv("HOLYARRS_PLUGIN_MS_FAKE")
	if addr == "" || fake == "" {
		t.Skip("only for the browser spec")
	}
	const id = "fake-ms"
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	v, err := secrets.Open(ctx, st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	// The fake's plays name these ids; anything else it lists is skipped.
	err = st.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO titles(created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, why_added, source_ids) VALUES ('2026-12-01T00:00:00Z', '{}', '2026-12-01T00:00:00Z', '{}', 'movie', 'Harbour Lights', 'harbour lights', 'local', 'by_hand', '{"tmdb":"900101"}')`,
			`INSERT INTO titles(created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, why_added, source_ids) VALUES ('2026-12-01T00:00:00Z', '{}', '2026-12-01T00:00:00Z', '{}', 'show', 'Paper Moons', 'paper moons', 'local', 'by_hand', '{"tvdb":"900201"}')`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := newPluginHooks()
	t.Cleanup(func() { sources.PluginTransport = nil })
	hub := webserver.NewLiveHub(webserver.LiveOptions{})
	hub.Tap(reg.Publish)
	au := accounts.New(st, accounts.Options{Vault: v})
	media := &mediaservers.Linker{Store: st, Vault: v, PluginServer: pluginMediaServer(reg)}
	au.SetMediaLinks(accounts.MediaLinks{Servers: media.LinkServers, Accounts: media.ServerAccounts, Linked: media.ReadWatchHistorySoon})
	a := buildHandlers(services{Store: st, Queue: jobs.New(st, jobs.Options{Workers: 1}), Metadata: metadata.Lab(), Version: "test", Auth: au, Secrets: v, Live: hub, PluginHooks: reg, Media: media})
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(a.Handler())
	_ = srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)
	t.Cleanup(func() { media.Stop(); media.Wait() })

	tok := accounts.IssuePluginToken(id, []string{"media-servers.provider"})
	cmd := exec.CommandContext(ctx, "node", fake)
	cmd.Env = append(os.Environ(), "HOLYARRS_PLUGIN_TARGET="+srv.URL, "HOLYARRS_PLUGIN_TOKEN="+tok)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = cmd.Wait()
		// What the Engine does when a plugin stops.
		accounts.RevokePluginToken(id)
		reg.Drop(id)
	}()
	// The app stays up after the fake stops, so the spec can read what stays.
	time.Sleep(30 * time.Minute)
}
