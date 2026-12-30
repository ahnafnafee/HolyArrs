package mediaservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// pathSilo answers scans as Silo does: 400 for a folder in none of its
// libraries.
func pathSilo(t *testing.T, libraries string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/system/info":
			_, _ = io.WriteString(w, `{"server_version":"0.9.0","api_major":2}`)
		case "/api/v2/scan/capabilities":
			_, _ = io.WriteString(w, `{}`)
		case "/api/v2/libraries":
			_, _ = io.WriteString(w, libraries)
		case "/api/v2/scan":
			var b siloScanBody
			_ = json.NewDecoder(r.Body).Decode(&b)
			if !strings.HasPrefix(b.Path, "/media/") {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusAccepted)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

const twoLibraries = `{"items":[{"id":"1","type":"movies","paths":["/media/movies"],"enabled":true},{"id":"2","type":"series","paths":["/media/tv"],"enabled":true}]}`

func setupDone(t *testing.T, w *world) {
	t.Helper()
	if err := w.s.Write(t.Context(), func(tx *sql.Tx) error {
		return database.PutSetting(tx, "this_app", "first_run_done", "1", domain.System, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
}

// Movies are mapped and TV is not: Test names the TV folder, an import keeps
// that line, and the missing pair ends it.
func TestSiloNamesTheUnmappedFolder(t *testing.T) {
	w := newWorld(t)
	setupDone(t, w)
	srv := pathSilo(t, twoLibraries)
	base := filepath.Dir(w.lib)
	tv := filepath.Join(base, "tv")
	show, _ := addTitle(t, w, base, "tv", "show", "Copper Valley", "Copper Valley", "Copper Valley/Episode.mkv")
	ctx := t.Context()
	in := Input{Name: "Silo", Kind: "silo", URL: srv.URL, Token: tok, PathFrom: w.lib, PathTo: "/media/movies"}
	m, err := Add(ctx, w.s, w.v, in, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	l := &Linker{Store: w.s, Vault: w.v, Delay: time.Hour}
	if _, err := l.Test(ctx, m); doctor.Of(err) != doctor.Folder || err.Error() != doctor.FolderLine(tv) {
		t.Fatalf("test says %v", err)
	}
	if got := mustGet(t, w, m.ID).LastError; got != doctor.FolderLine(tv) {
		t.Fatalf("Test kept %q", got)
	}
	l.Watch(ctx)
	folder := filepath.Join(tv, "Copper Valley")
	imported := func() {
		if err := w.s.AddEvent(ctx, &domain.Event{Kind: "import_done", TitleID: &show, Summary: "import_done"}); err != nil {
			t.Fatal(err)
		}
		waitPending(t, l, folder, Created)
		l.Flush(ctx)
	}
	imported()
	if got := mustGet(t, w, m.ID).LastError; got != doctor.FolderLine(folder) {
		t.Fatalf("import kept %q", got)
	}
	in.Token, in.ExtraPathMappings = "", []domain.MediaServerPath{{PathFrom: tv, PathTo: "/media/tv"}}
	if m, err = Change(ctx, w.s, w.v, m.ID, in, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Test(ctx, m); err != nil {
		t.Fatalf("test with both pairs: %v", err)
	}
	imported()
	if got := mustGet(t, w, m.ID).LastError; got != "" {
		t.Fatalf("import with both pairs kept %q", got)
	}
}

func TestSiloMissingFolders(t *testing.T) {
	cases := []struct {
		name, libraries, to, set string
		off, setup, want         bool
		inside                   bool // pairs for folders inside the Library folder
	}{
		{name: "same folder", libraries: twoLibraries, to: "/media/movies"},
		{name: "slash at the end", libraries: twoLibraries, to: "/media/movies/"},
		{name: "inside a library", libraries: twoLibraries, to: "/media/movies/4k"},
		{name: "split over libraries", libraries: twoLibraries, to: "/media"},
		{name: "a name that only starts the same", libraries: twoLibraries, to: "/media/movies2", want: true},
		{name: "another folder", libraries: twoLibraries, to: "/films", want: true},
		{name: "letter case", libraries: twoLibraries, to: "/Media/Movies", want: true},
		{name: "library over the whole disk", libraries: `{"items":[{"id":"1","type":"mixed","paths":["/"]}]}`, to: "/films"},
		{name: "library turned off", libraries: `{"items":[{"id":"1","type":"mixed","paths":["/films"],"enabled":false}]}`, to: "/films"},
		{name: "no libraries", libraries: `{"items":[]}`, to: "/films"},
		{name: "no paths listed", libraries: `{"items":[{"id":"1","type":"movies"},{"id":"2","paths":[""]}]}`, to: "/films"},
		{name: "not a list", libraries: `<html>`, to: "/films"},
		{name: "address typed as a path", libraries: twoLibraries, to: "http://user:pw@host/films"},
		{name: "look only", libraries: twoLibraries, to: "/films", set: "look_only = 1"},
		{name: "stand-in", libraries: twoLibraries, to: "/films", set: "stand_in = 1"},
		{name: "music", libraries: twoLibraries, to: "/films", set: "kind = 'music'"},
		{name: "told of nothing", libraries: twoLibraries, to: "/films", off: true},
		{name: "first-run setup", libraries: twoLibraries, to: "/films", setup: true},
		{name: "pairs for folders inside it", libraries: twoLibraries, to: "/media/movies", inside: true},
	}
	w := newWorld(t)
	setupDone(t, w)
	var libraries string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, libraries) }))
	t.Cleanup(srv.Close)
	l, saved := addSilo(t, w, srv.URL, tok)
	set := func(q string, args ...any) {
		t.Helper()
		if err := w.s.Write(t.Context(), func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			libraries = c.libraries
			m := saved
			m.PathTo = c.to
			if c.inside {
				m.PathFrom = filepath.Join(w.lib, "kids")
			}
			if c.off {
				m.OnImport, m.OnRename, m.OnDelete = false, false, false
			}
			set("UPDATE library_folders SET kind = 'movie', look_only = 0, stand_in = 0")
			if c.set != "" {
				set("UPDATE library_folders SET " + c.set)
			}
			if c.setup {
				set("DELETE FROM settings WHERE key = 'first_run_done'")
				defer setupDone(t, w)
			}
			if got := l.siloMissing(t.Context(), m); (len(got) > 0) != c.want {
				t.Fatalf("missing %q", got)
			}
		})
	}
}

// A renamed show folder: the old one is gone, so Silo is never asked to scan
// it, also when a file in it changed just before.
func TestSiloNeverScansARenamedFoldersOldName(t *testing.T) {
	w := newWorld(t)
	old := filepath.Join(w.lib, "Old Name")
	srv, calls := fakeServer(t, "silo", "")
	l, m := addSilo(t, w, srv.URL, tok)
	ctx := t.Context()
	l.Queue(ctx, old, Modified)
	l.see(ctx, domain.Event{Kind: domain.EventTitleMoved, TitleID: &w.title, Data: map[string]any{"old_folder": old}})
	l.Flush(ctx)
	if got := scanPaths(t, calls()); !reflect.DeepEqual(got, []string{"/data/movies/Arrival (2016)", "/data/movies"}) {
		t.Fatalf("scans %v", got)
	}
	if got := mustGet(t, w, m.ID).LastError; got != "" {
		t.Fatalf("kept %q", got)
	}
}

// Only a refused folder gets the folder line; a wrong key keeps its own.
func TestSiloFailLine(t *testing.T) {
	w := newWorld(t)
	for status, want := range map[int]string{400: doctor.FolderLine("/media/tv/A"), 409: "the server answered 409", 403: doctor.Line(doctor.Auth)} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
		_, err := Add(t.Context(), w.s, w.v, Input{Name: srv.URL, Kind: "silo", URL: srv.URL, Token: tok}, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		ms, _ := enabledServers(context.Background(), w.s.Read())
		l := &Linker{Store: w.s, Vault: w.v}
		if got := failLine(l.Tell(t.Context(), ms[len(ms)-1], []Update{{Path: "/media/tv/A", Change: Created}})); got != want {
			t.Errorf("%d: %q", status, got)
		}
		if status == 400 {
			if got := failLine(l.Tell(t.Context(), ms[len(ms)-1], []Update{{Path: "http://user:pw@host/tv", Change: Created}})); got != "the server answered 400" {
				t.Errorf("address kept: %q", got)
			}
		}
		srv.Close()
	}
}

// While calls are held back a Test still says something: a kept folder line
// is about an earlier answer, so it says the server is not answering.
func TestSiloHeldBackTestHasWords(t *testing.T) {
	w := newWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	t.Cleanup(srv.Close)
	l, m := addSilo(t, w, srv.URL, tok)
	m.LastError = doctor.FolderLine("/tv")
	for range 12 {
		_, err := l.Test(t.Context(), m)
		if errors.Is(err, outbound.ErrSuppressed) {
			if err.Error() != doctor.Line(doctor.Timeout) {
				t.Fatalf("held back says %q", err)
			}
			return
		}
	}
	t.Fatal("calls were never held back")
}
