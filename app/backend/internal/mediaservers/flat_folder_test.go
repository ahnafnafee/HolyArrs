package mediaservers

import (
	"context"
	"database/sql"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// flatten makes the world's movie a flat one: its Version has no folder name,
// the Library folder is flat and the file sits directly in it.
func (w *world) flatten(t *testing.T) {
	t.Helper()
	err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE library_folders SET flat = 1"); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE versions SET folder_name = '' WHERE title_id = ?", w.title)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A movie in a flat Library folder is told to the media server by the
// Library folder root, for an import, a rename and a delete.
func TestFlatLibraryFolderIsToldByItsRoot(t *testing.T) {
	for _, c := range []struct {
		name, kind string
		data       map[string]any
		change     string
	}{
		{"import", "import_done", nil, Created},
		{"rename", domain.EventRenamed, nil, Modified},
		{"delete", domain.EventMovieFileRemoved, map[string]any{"delete_files": true}, Deleted},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.flatten(t)
			l := &Linker{Store: w.s, Vault: w.v, Delay: time.Hour}
			l.Watch(context.Background())
			w.emit(t, c.kind, c.data)
			waitPending(t, l, w.lib, c.change)
			l.mu.Lock()
			defer l.mu.Unlock()
			if len(l.pending) != 1 {
				t.Fatalf("queued %v, want only the Library folder root", l.pending)
			}
		})
	}
}

// Plex gets a partial scan of the Library folder root, not a whole-library scan.
func TestFlatLibraryFolderPlexScansItsRoot(t *testing.T) {
	w := newWorld(t)
	w.flatten(t)
	srv, calls := fakeServer(t, "plex", w.lib)
	ctx := context.Background()
	if _, err := Add(ctx, w.s, w.v, Input{Name: "Plex", Kind: "plex", URL: srv.URL + "/", Token: tok}, domain.System); err != nil {
		t.Fatal(err)
	}
	l := &Linker{Store: w.s, Vault: w.v, Delay: time.Hour}
	l.Watch(ctx)
	w.emit(t, "import_done", nil)
	waitPending(t, l, w.lib, Created)
	l.Flush(ctx)
	cs := calls()
	if len(cs) != 2 || cs[1].path != "/library/sections/1/refresh" {
		t.Fatalf("calls %+v", cs)
	}
	if q, _ := url.ParseQuery(cs[1].query); q.Get("path") != w.lib {
		t.Fatalf("scan path %q, want %q", cs[1].query, w.lib)
	}
}

// A Library folder with a folder per title still names that folder, never the root.
func TestFolderPerTitleStillNamesTheTitleFolder(t *testing.T) {
	w := newWorld(t)
	l := &Linker{Store: w.s, Vault: w.v, Delay: time.Hour}
	l.Watch(context.Background())
	w.emit(t, "import_done", nil)
	waitPending(t, l, w.folder(), Created)
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, root := l.pending[w.lib]; root || len(l.pending) != 1 {
		t.Fatalf("queued %v, want only %s", l.pending, w.folder())
	}
}

// A flat root is a library's own folder: Jellyfin refreshes that library, not
// every library. Without Flat the old rule holds (see TestJellyfinRefreshFallsBackToFull).
func TestFlatLibraryFolderJellyfinRefreshesItsLibrary(t *testing.T) {
	srv, calls := fakeJellyfin(t, nil)
	m, l := jellyfinServer(t, srv.URL)
	if err := l.Tell(context.Background(), m, []Update{{Path: "/media/movies", Change: Created, Flat: true}}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(refreshed(t, calls()), ","); got != "lib-mv" {
		t.Fatalf("refreshed %s, want lib-mv", got)
	}
}

// Flush marks the root of a flat Library folder, so Silo scans it, also for a
// delete (only a file is gone), and a folder-per-title delete still scans the parent.
func TestFlatLibraryFolderSiloDeleteScansTheRoot(t *testing.T) {
	w := newWorld(t)
	w.flatten(t)
	srv, calls := fakeServer(t, "silo", "")
	l, _ := addSilo(t, w, srv.URL, tok)
	l.pending = map[string]string{w.lib: Deleted}
	l.Flush(context.Background())
	if got := scanPaths(t, calls()); !reflect.DeepEqual(got, []string{"/data/movies"}) {
		t.Fatalf("scans %v, want the root /data/movies", got)
	}
}
