package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/health"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins/hooks"
)

// TestPluginImportCheckEndToEnd: a fake checker plugin, polling over
// HTTP with its token, gets the album job (tracks with lengths) and its
// reject comes back to the importer with the plugin named. A plugin
// without sources.import-check gets 403 and is never asked.
func TestPluginImportCheckEndToEnd(t *testing.T) {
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
	reg := newPluginHooks()
	au := accounts.New(st, accounts.Options{Vault: v})
	a := buildHandlers(services{Store: st, Queue: jobs.New(st, jobs.Options{Workers: 1}), Metadata: metadata.Lab(), Version: "test", Auth: au, Secrets: v,
		Live: webserver.NewLiveHub(webserver.LiveOptions{}), PluginHooks: reg})
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)

	full := accounts.IssuePluginToken("fp", []string{"sources.import-check"})
	none := accounts.IssuePluginToken("reader", []string{"sources.releases"})
	t.Cleanup(func() { accounts.RevokePluginToken("fp"); accounts.RevokePluginToken("reader"); reg.Drop("fp") })
	q := stubPlugin{t: t, base: srv.URL, tok: none}
	if code, _ := q.do("GET", "/api/v1/plugin-hooks/import-check", nil); code != http.StatusForbidden {
		t.Fatalf("import-check without its scope: %d", code)
	}
	var got hooks.ImportCheckJob
	p := stubPlugin{t: t, base: srv.URL, tok: full}
	p.serve(ctx, "import-check", func(j hooks.Job) any {
		_ = json.Unmarshal(j.Payload, &got)
		return hooks.ImportCheckAnswer{Answer: "reject", Reason: "track 2 is 40 s, expected 3:03"}
	})
	waitProvider(t, reg, hooks.ImportCheck, "fp")

	im := &importer.Importer{}
	tr := wireImportCheck(im, reg.Broker, func() *plugins.Engine { return nil }, &health.Engine{})
	rel := int64(9)
	ans := im.Check(ctx, importer.CheckAsk{Download: domain.Download{Meta: database.Meta{ID: 5}, ReleaseID: &rel}, Protocol: "torrent", Kind: "album", Title: "Lab Band",
		Album: "First Light", Tracks: []importer.CheckTrack{{Disc: 1, Number: 1, Title: "Dawn", Seconds: 183}}, Files: []string{"/downloads/x/01.flac"}})
	if ans.Answer != importer.CheckReject || ans.Reason != "fp: track 2 is 40 s, expected 3:03" {
		t.Fatalf("answer %+v", ans)
	}
	if got.DownloadID != 5 || got.ReleaseID != 9 || got.Kind != "album" || got.Artist != "Lab Band" || got.Album != "First Light" ||
		len(got.Tracks) != 1 || got.Tracks[0].Seconds != 183 || len(got.Files) != 0 {
		// Files stay out: no plugins engine, so no folder was granted.
		t.Fatalf("plugin got %+v", got)
	}
	if len(tr.Now()) != 0 {
		t.Fatalf("health trouble %v", tr.Now())
	}
}
