package downloads

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// oneListSab is a SAB-like app with one job list for queue and history, as
// Decypharr has: a delete takes the job and its folder wherever it is asked,
// and a delete of a job that is gone answers 500.
type oneListSab struct {
	name, folder string // the one job; name "" once it is deleted
	stuck        bool   // a delete fails and the job stays
	down         bool   // answers nothing after the first delete
	refuseKey    bool   // refuses the key after the first delete
	deletes      int
}

func (f *oneListSab) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if f.deletes > 0 && f.refuseKey {
		http.Error(w, "API Key Incorrect", http.StatusForbidden)
		return
	}
	if f.deletes > 0 && f.down {
		panic(http.ErrAbortHandler)
	}
	if q.Get("name") == "delete" {
		f.deletes++
		if f.name == "" || f.stuck {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"status":false,"error":"All deletions failed"}`)
			return
		}
		f.name = ""
		_ = os.RemoveAll(f.folder)
		_, _ = io.WriteString(w, `{"status":true}`)
		return
	}
	slots := ""
	if q.Get("mode") == "history" && f.name != "" {
		slots = `{"nzo_id":"` + hash + `","name":"` + f.name + `","status":"Completed","storage":` + jsonStr(filepath.ToSlash(f.folder)) + `}`
	}
	_, _ = io.WriteString(w, `{"queue":{"slots":[]},"history":{"slots":[`+slots+`]}}`)
}

func (f *oneListSab) client(t *testing.T) *Sabnzbd {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return NewSabnzbd(srv.URL, sabKey, srv.Client())
}

// An imported download leaves such an app without a false failure, and
// History does not say that files the app deleted were kept.
func TestClearFinishedInAnAppWithOneJobList(t *testing.T) {
	for _, c := range []struct{ kind, name, sql string }{
		{"movie", "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS", ""},
		{"episode", "Lab.Show.S01E02.1080p.WEB.H264-GRP", `UPDATE titles SET kind = 'show'; UPDATE items SET kind = 'episode', numbers = '{"season":1,"episode":2}'; UPDATE releases SET name = 'Lab.Show.S01E02.1080p.WEB.H264-GRP'`},
	} {
		t.Run(c.kind, func(t *testing.T) {
			w, m, id, _ := usenetDownload(t)
			if c.sql != "" {
				w.exec(t, c.sql)
			}
			share := t.TempDir()
			f := &oneListSab{name: c.name, folder: filepath.Join(share, c.name)}
			if err := os.MkdirAll(f.folder, 0o755); err != nil {
				t.Fatal(err)
			}
			w.exec(t, "UPDATE downloaders SET path_map = ?", `[{"theirs":`+jsonStr(filepath.ToSlash(share))+`,"ours":`+jsonStr(share)+`}]`)
			useEngine(m, f.client(t))
			m.ClearFinished(context.Background(), id)
			if n := countEvents(t, w, "download_not_removed", id); n != 0 {
				t.Errorf("%d false failures in History", n)
			}
			if at, _ := clearWait(t, w, id); at.Valid {
				t.Error("still waiting to clear a job that is gone")
			}
			var said string
			_ = w.s.ReadEvents().QueryRow("SELECT summary FROM events WHERE kind = 'download_removed' AND download_id = ?", id).Scan(&said)
			if !strings.Contains(said, "and its files") || strings.Contains(said, "kept") {
				t.Errorf("History said %q", said)
			}
		})
	}
}

// Only the app's own answer that the job is gone counts as removed.
func TestSabnzbdRemoveInAnAppWithOneJobList(t *testing.T) {
	for _, c := range []struct {
		name string
		app  oneListSab
		ok   func(error) bool
	}{
		{"removed", oneListSab{name: "x"}, func(err error) bool { return err == nil }},
		{"gone before", oneListSab{}, func(err error) bool { return errors.Is(err, ErrNotFound) }},
		{"refused, still there", oneListSab{name: "x", stuck: true}, func(err error) bool { return err != nil && strings.Contains(err.Error(), "500") }},
		{"goes down", oneListSab{name: "x", down: true}, func(err error) bool { return err != nil && !errors.Is(err, ErrNotFound) }},
		{"refuses the key", oneListSab{name: "x", refuseKey: true}, func(err error) bool { return errors.Is(err, ErrAuth) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := c.app.client(t).Remove(context.Background(), hash, true); !c.ok(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}
