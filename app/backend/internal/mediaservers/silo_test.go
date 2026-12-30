package mediaservers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func addSilo(t *testing.T, w *world, url, key string) (*Linker, domain.MediaServer) {
	t.Helper()
	if _, err := Add(context.Background(), w.s, w.v, Input{Name: "Silo", Kind: "silo", URL: url, Token: key, PathFrom: w.lib, PathTo: "/data/movies"}, domain.System); err != nil {
		t.Fatal(err)
	}
	return &Linker{Store: w.s, Vault: w.v, Delay: time.Hour}, mustGet(t, w, 1)
}

func scanPaths(t *testing.T, cs []call) []string {
	t.Helper()
	var out []string
	for _, c := range cs {
		if c.path != "/api/v2/scan" {
			continue
		}
		if c.method != http.MethodPost || c.token != tok {
			t.Fatalf("scan call %+v", c)
		}
		var body struct {
			Path      string `json:"path"`
			LibraryID string `json:"library_id"`
		}
		_ = json.Unmarshal([]byte(c.body), &body)
		out = append(out, body.Path+body.LibraryID)
	}
	return out
}

// An import scans the movie folder, mapped to Silo's own path, with the
// bearer key; a delete scans the folder that held it.
func TestSiloScansChangedFolders(t *testing.T) {
	w := newWorld(t)
	srv, calls := fakeServer(t, "silo", "")
	l, _ := addSilo(t, w, srv.URL, tok)
	ctx := context.Background()
	l.Watch(ctx)
	w.emit(t, "import_done", nil)
	waitPending(t, l, w.folder(), Created)
	l.Flush(ctx)
	if got := scanPaths(t, calls()); !reflect.DeepEqual(got, []string{"/data/movies/Arrival (2016)"}) {
		t.Fatalf("import scans %v", got)
	}
	w.emit(t, domain.EventTitleRemoved, map[string]any{"delete_files": true})
	waitPending(t, l, w.folder(), Deleted)
	l.Flush(ctx)
	if got := scanPaths(t, calls()); len(got) != 2 || got[1] != "/data/movies" {
		t.Fatalf("delete scans %v", got)
	}
	if strings.Contains(calls()[0].path, "/Library/") {
		t.Fatal("Silo got a Jellyfin-style call")
	}
}

// One refused folder does not stop the others; its refusal is kept.
func TestSiloTellKeepsGoingAfterARefusal(t *testing.T) {
	w := newWorld(t)
	srv, calls := fakeServer(t, "silo", "")
	l, m := addSilo(t, w, srv.URL, tok)
	err := l.Tell(context.Background(), m, []Update{
		{Path: "/elsewhere/Heat (1995)", Change: Created},
		{Path: "/data/movies/Heat (1995)", Change: Created},
		{Path: "/data/movies/Heat (1995)", Change: Modified},
	})
	if err == nil {
		t.Fatal("refusal lost")
	}
	if got := scanPaths(t, calls()); !reflect.DeepEqual(got, []string{"/elsewhere/Heat (1995)", "/data/movies/Heat (1995)"}) {
		t.Fatalf("scans %v", got)
	}
}

func TestSiloTestNamesSilo(t *testing.T) {
	w := newWorld(t)
	srv, _ := fakeServer(t, "silo", "/data/movies")
	l, m := addSilo(t, w, srv.URL, tok)
	res, err := l.Test(context.Background(), m)
	if err != nil || res != "Silo 0.9.0" {
		t.Fatalf("test %q %v", res, err)
	}
}

// Jellyfin, or Silo's own Jellyfin-style port, has no /api/v2.
func TestSiloTestRefusesJellyfin(t *testing.T) {
	w := newWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/System/Info" {
			_, _ = io.WriteString(w, `{"ServerName":"Real Jellyfin","Version":"10.11.0"}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	l, m := addSilo(t, w, srv.URL, tok)
	if _, err := l.Test(context.Background(), m); doctor.Of(err) != doctor.WrongApp {
		t.Fatalf("want wrong app, got %v", err)
	}
}

// A key that is not a full-access admin key is refused, in the usual words.
func TestSiloTestWrongKey(t *testing.T) {
	w := newWorld(t)
	srv, _ := fakeServer(t, "silo", "")
	l, m := addSilo(t, w, srv.URL, "sa_scoped")
	if _, err := l.Test(context.Background(), m); doctor.Of(err) != doctor.Auth {
		t.Fatalf("want auth, got %v", err)
	}
}

func TestSiloUnreachable(t *testing.T) {
	w := newWorld(t)
	srv, _ := fakeServer(t, "silo", "")
	l, m := addSilo(t, w, srv.URL, tok)
	srv.Close()
	if _, err := l.Test(context.Background(), m); doctor.Of(err) != doctor.Refused {
		t.Fatalf("want refused, got %v", err)
	}
}

// Silo lists its switched-on film and show libraries; mixed, disabled and
// book libraries are left out. A library scan names the library.
func TestSiloLibrariesAndScan(t *testing.T) {
	w := newWorld(t)
	srv, calls := fakeServer(t, "silo", "/films")
	l, m := addSilo(t, w, srv.URL, tok)
	ctx := context.Background()
	libs, err := l.Libraries(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, lib := range libs {
		got = append(got, lib.Key+":"+lib.Kind+":"+strings.Join(lib.Paths, ","))
	}
	if want := []string{"1:movie:/films", "2:show:/tv,/tv2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("libraries %v", got)
	}
	if err := l.Scan(ctx, m, []string{"2"}); err != nil {
		t.Fatal(err)
	}
	if got := scanPaths(t, calls()); !reflect.DeepEqual(got, []string{"2"}) {
		t.Fatalf("library scans %v", got)
	}
}

func TestSiloIsVideoOnly(t *testing.T) {
	if !isVideoOnly(domain.MediaServer{Kind: "silo"}) || isVideoOnly(domain.MediaServer{Kind: "jellyfin"}) {
		t.Fatal("video-only kinds")
	}
}

// A deleted folder ending in a slash still scans its parent, and a deleted
// folder at the top of a drive never asks Silo to scan the whole drive.
func TestSiloTellDeletedEdges(t *testing.T) {
	w := newWorld(t)
	srv, calls := fakeServer(t, "silo", "")
	l, m := addSilo(t, w, srv.URL, tok)
	_ = l.Tell(context.Background(), m, []Update{
		{Path: `D:\Movies`, Change: Deleted},
		{Path: "/data/movies/Heat (1995)/", Change: Deleted},
	})
	if got := scanPaths(t, calls()); !reflect.DeepEqual(got, []string{"/data/movies"}) {
		t.Fatalf("scans %v", got)
	}
}

func TestSiloHistoryKeepsFirstRejectedScan(t *testing.T) {
	w := newWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var scan siloScanBody
		if err := json.NewDecoder(r.Body).Decode(&scan); err != nil {
			t.Error(err)
		}
		switch scan.Path {
		case "/data/movies/A":
			w.WriteHeader(http.StatusAccepted)
		case "/data/movies/B":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error_code":"malformed_request","message":"https://user:password@private","path":"/echo","token":"`+tok+`"}`)
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(srv.Close)
	l, _ := addSilo(t, w, srv.URL, tok)
	ctx := context.Background()
	l.pending = map[string]string{w.lib + "/A": Created, w.lib + "/B/Removed": Deleted, w.lib + "/C": Modified}
	l.Flush(ctx)
	events, err := w.s.RecentEvents(ctx, 1)
	if err != nil || len(events) != 1 || events[0].Kind != domain.EventMediaFailed {
		t.Fatalf("events %v, %v", events, err)
	}
	d := events[0].Data
	if d["http_status"] != float64(400) || d["error_code"] != "malformed_request" || d["media_server_kind"] != "silo" ||
		d["folder"] != "/data/movies/B" || d["change"] != Deleted || d["error"] != "the server answered 400" {
		t.Fatalf("wrong failure: %v", d)
	}
	if !reflect.DeepEqual(d["paths"], []any{"/data/movies/A", "/data/movies/B/Removed", "/data/movies/C"}) {
		t.Fatalf("lost batch: %v", d)
	}
	b, _ := json.Marshal(events[0])
	for _, secret := range []string{tok, srv.URL, "private", "password", "/echo"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("unexpected reply or address in %s", b)
		}
	}
}

func TestSiloScanCodeDropsUntrustedText(t *testing.T) {
	for _, body := range []string{`{"error_code":"sa_secret"}`, `{"error_code":"https://private"}`, `{"message":"malformed_request"}`, `<html>private</html>`} {
		if got := siloScanCode([]byte(body)); got != "" {
			t.Errorf("kept %q", got)
		}
	}
}

func TestSiloHistoryTimeoutIsNotARejection(t *testing.T) {
	w := newWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	l, m := addSilo(t, w, srv.URL, tok)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	sent := []Update{{Path: "/data/movies/A", Change: Created}}
	err := l.Tell(ctx, m, sent)
	if doctor.Of(err) != doctor.Timeout {
		t.Fatalf("want timeout, got %v", err)
	}
	l.record(ctx, m, sent, err)
	events, err := w.s.RecentEvents(context.Background(), 1)
	if err != nil || len(events) != 1 || events[0].Kind != domain.EventMediaFailed {
		t.Fatalf("events %v, %v", events, err)
	}
	d := events[0].Data
	if d["http_status"] != nil || d["folder"] != nil || d["error"] != doctor.Line(doctor.Timeout) {
		t.Fatalf("unexpected timeout details: %v", d)
	}
}

func TestSiloScansTwoMappedLibraries(t *testing.T) {
	w := newWorld(t)
	srv, calls := fakeServer(t, "silo", "")
	base := filepath.Dir(w.lib)
	show, _ := addTitle(t, w, base, "tv-i", "show", "Copper Valley", "Copper Valley", "Copper Valley/Episode.mkv")
	ctx := t.Context()
	_, err := Add(ctx, w.s, w.v, Input{Name: "Silo", Kind: "silo", URL: srv.URL, Token: tok,
		PathFrom: filepath.Join(base, "tv-i"), PathTo: "/mnt/media/i/data/tv",
		ExtraPathMappings: []domain.MediaServerPath{{PathFrom: w.lib, PathTo: "/mnt/media/h/data/movies"}}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	l := &Linker{Store: w.s, Vault: w.v, Delay: time.Hour}
	l.Watch(ctx)
	w.emit(t, "import_done", nil)
	if err := w.s.AddEvent(ctx, &domain.Event{Kind: "import_done", TitleID: &show, Summary: "import_done"}); err != nil {
		t.Fatal(err)
	}
	waitPending(t, l, w.folder(), Created)
	waitPending(t, l, filepath.Join(base, "tv-i", "Copper Valley"), Created)
	l.Flush(ctx)
	want := []string{"/mnt/media/h/data/movies/Arrival (2016)", "/mnt/media/i/data/tv/Copper Valley"}
	if got := scanPaths(t, calls()); !reflect.DeepEqual(got, want) {
		t.Fatalf("import scans %v", got)
	}
	w.emit(t, domain.EventTitleRemoved, map[string]any{"delete_files": true})
	waitPending(t, l, w.folder(), Deleted)
	l.Flush(ctx)
	if got := scanPaths(t, calls()); !reflect.DeepEqual(got, append(want, "/mnt/media/h/data/movies")) {
		t.Fatalf("delete scans %v", got)
	}
}
