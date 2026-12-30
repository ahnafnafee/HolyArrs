package mediaservers

import (
	"database/sql"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A title that changed folder is told in both places, so it does not stay
// twice in a media server until that server's own scan.
func TestBothPlacesAreToldWhenATitleChangesFolder(t *testing.T) {
	for _, c := range []struct{ kind, event string }{
		{"movie", domain.EventTitleMoved}, {"show", domain.EventTitleMoved}, {"artist", domain.EventTitleMoved},
		{"movie", domain.EventRenamed}, {"artist", domain.EventRenamed},
	} {
		t.Run(c.kind+" "+c.event, func(t *testing.T) {
			w := newWorld(t)
			setKind(t, w, c.kind)
			l, told := addEmby(t, w, Input{})
			old := filepath.Join(t.TempDir(), "Arrival")
			l.Queue(t.Context(), old, Modified) // a change just before no longer counts
			l.see(t.Context(), domain.Event{Kind: c.event, TitleID: &w.title, Data: map[string]any{"old_folder": old}})
			if l.kinds[old] != c.kind || l.kinds[w.folder()] != c.kind {
				t.Fatalf("kinds %v", l.kinds)
			}
			l.Flush(t.Context())
			if got, want := told(), map[string]string{old: Deleted, w.folder(): Modified}; !maps.Equal(got, want) {
				t.Fatalf("told %v, want %v", got, want)
			}
		})
	}
}

// A folder a title left can still be there: a flat Library folder, one that
// other movies share, one with files left behind, or the same folder in
// another case. It is never called deleted, and what was gathered for the
// titles that stay is still told.
func TestAFolderThatIsStillThereIsNotDeleted(t *testing.T) {
	for _, c := range []struct {
		name                         string
		gathered                     string // for a neighbour in the folder
		onImport, onRename, onDelete bool
		want                         string // "" = not told
	}{
		{"nothing else changed", "", true, true, true, Modified},
		{"a neighbour was imported", Created, true, true, true, Modified},
		{"imported, server skips deletes", Created, true, true, false, Modified},
		{"imported, server wants only imports", Created, true, false, false, Modified},
		{"imported, server wants only deletes", Created, false, false, true, Modified},
		{"server skips deletes", "", true, true, false, ""},
		{"renamed neighbour, server wants only imports", Modified, true, false, false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			l, told := addEmby(t, w, Input{OnImport: &c.onImport, OnRename: &c.onRename, OnDelete: &c.onDelete})
			shared := t.TempDir()
			see := func() {
				l.see(t.Context(), domain.Event{Kind: domain.EventTitleMoved, TitleID: &w.title, Data: map[string]any{"old_folder": shared}})
			}
			for _, importFirst := range []bool{true, false} { // the order does not matter
				if !importFirst {
					see()
				}
				if c.gathered != "" {
					l.Queue(t.Context(), shared, c.gathered)
				}
				if importFirst {
					see()
				}
				l.Flush(t.Context())
				if got := told()[shared]; got != c.want {
					t.Fatalf("import first %v: told %q, want %q", importFirst, got, c.want)
				}
			}
		})
	}
}

// Only the copy that changed is told, 4K next to HD, and only the album, not
// the whole artist.
func TestOnlyTheChangedCopyOrAlbumIsTold(t *testing.T) {
	t.Run("4K next to HD", func(t *testing.T) {
		w := newWorld(t)
		l, told := addEmby(t, w, Input{})
		var slot int64
		if err := w.s.Write(t.Context(), func(tx *sql.Tx) error {
			var hd int64
			if err := tx.QueryRow("SELECT id FROM versions WHERE title_id = ?", w.title).Scan(&hd); err != nil {
				return err
			}
			lf, pr := int64(0), int64(0)
			if err := tx.QueryRow("SELECT library_folder_id, pick_rules_id FROM versions WHERE id = ?", hd).Scan(&lf, &pr); err != nil {
				return err
			}
			if _, err := database.Insert(tx, "versions", &mediafiles.Version{TitleID: w.title, Label: "4K", PickRulesID: pr, LibraryFolderID: lf, FolderName: "Arrival (2016) 4K"}, domain.System); err != nil {
				return err
			}
			it := &mediafiles.Item{TitleID: w.title, Kind: "movie"}
			if _, err := database.Insert(tx, "items", it, domain.System); err != nil {
				return err
			}
			sl := &mediafiles.Slot{ItemID: it.ID, VersionID: hd, State: mediafiles.SlotWanted}
			_, err := database.Insert(tx, "slots", sl, domain.System)
			slot = sl.ID
			return err
		}); err != nil {
			t.Fatal(err)
		}
		old := filepath.Join(w.lib, "Arrival")
		l.see(t.Context(), domain.Event{Kind: domain.EventRenamed, TitleID: &w.title, Data: map[string]any{"old_folder": old, "slot_ids": []int64{slot}}})
		l.Flush(t.Context())
		if got, want := told(), map[string]string{old: Deleted, w.folder(): Modified}; !maps.Equal(got, want) {
			t.Fatalf("told %v, want %v", got, want)
		}
	})
	t.Run("album", func(t *testing.T) {
		w := newWorld(t)
		setKind(t, w, "artist")
		l, told := addEmby(t, w, Input{})
		old := filepath.Join(w.folder(), "Old Days")
		l.see(t.Context(), domain.Event{Kind: domain.EventRenamed, TitleID: &w.title, Data: map[string]any{"old_folder": old, "to": "Arrival (2016)/Old Days (2010)/01.flac"}})
		l.Flush(t.Context())
		if got, want := told(), map[string]string{old: Deleted, filepath.Join(w.folder(), "Old Days (2010)"): Modified}; !maps.Equal(got, want) {
			t.Fatalf("told %v, want %v", got, want)
		}
	})
}

// A move and an import of the same title in one batch: a server that only
// wants imports still hears of the new file, whichever came first.
func TestAnImportNextToAMoveIsStillTold(t *testing.T) {
	for _, moveFirst := range []bool{true, false} {
		w := newWorld(t)
		l, told := addEmby(t, w, Input{OnRename: &no, OnDelete: &no})
		move := domain.Event{Kind: domain.EventTitleMoved, TitleID: &w.title, Data: map[string]any{"old_folder": filepath.Join(t.TempDir(), "gone")}}
		es := []domain.Event{{Kind: "import_done", TitleID: &w.title}, move}
		if moveFirst {
			slices.Reverse(es)
		}
		for _, e := range es {
			l.see(t.Context(), e)
		}
		l.Flush(t.Context())
		if got, want := told(), map[string]string{w.folder(): Modified}; !maps.Equal(got, want) {
			t.Fatalf("move first %v: told %v, want %v", moveFirst, got, want)
		}
	}
}

// A share that answers with an error does not mean the folder is gone.
func TestAFolderThatCannotBeReadIsNotDeleted(t *testing.T) {
	w := newWorld(t)
	l, told := addEmby(t, w, Input{})
	old := filepath.Join(t.TempDir(), "a\x00b") // no system can look at this name
	l.see(t.Context(), domain.Event{Kind: domain.EventTitleMoved, TitleID: &w.title, Data: map[string]any{"old_folder": old}})
	l.Flush(t.Context())
	if got := told()[old]; got != Modified {
		t.Fatalf("told %q, want %q", got, Modified)
	}
}

// A long rename clears the old folders only after its last file. Silo refuses
// a folder that is gone by the time it looks, so it scans the one above.
func TestSiloScansAboveAFolderThatIsAboutToGo(t *testing.T) {
	w := newWorld(t)
	old := filepath.Join(w.lib, "Old Name")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	srv, calls := fakeServer(t, "silo", "")
	l, _ := addSilo(t, w, srv.URL, tok)
	l.see(t.Context(), domain.Event{Kind: domain.EventRenamed, TitleID: &w.title, Data: map[string]any{"old_folder": old}})
	l.Flush(t.Context())
	if got, want := scanPaths(t, calls()), []string{"/data/movies/Arrival (2016)", "/data/movies"}; !slices.Equal(got, want) {
		t.Fatalf("scans %v, want %v", got, want)
	}
}

// Whether the folder is gone is looked up when the batch is sent: a rename
// clears it only after the last file.
func TestTheOldFolderIsLookedAtWhenTheBatchIsSent(t *testing.T) {
	w := newWorld(t)
	l, told := addEmby(t, w, Input{})
	old := filepath.Join(t.TempDir(), "Arrival")
	if err := os.Mkdir(old, 0o755); err != nil {
		t.Fatal(err)
	}
	l.see(t.Context(), domain.Event{Kind: domain.EventRenamed, TitleID: &w.title, Data: map[string]any{"old_folder": old}})
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	l.Flush(t.Context())
	if got := told()[old]; got != Deleted {
		t.Fatalf("told %q, want %q", got, Deleted)
	}
}

// Out and back again within one batch: the title's folder is there, the one
// it was in for a moment is gone.
func TestAMoveThereAndBackEndsRight(t *testing.T) {
	w := newWorld(t)
	l, told := addEmby(t, w, Input{})
	if err := os.MkdirAll(w.folder(), 0o755); err != nil {
		t.Fatal(err)
	}
	away := filepath.Join(t.TempDir(), "Arrival (2016)")
	for _, old := range []string{w.folder(), away} {
		l.see(t.Context(), domain.Event{Kind: domain.EventTitleMoved, TitleID: &w.title, Data: map[string]any{"old_folder": old}})
	}
	l.Flush(t.Context())
	if got, want := told(), map[string]string{away: Deleted, w.folder(): Modified}; !maps.Equal(got, want) {
		t.Fatalf("told %v, want %v", got, want)
	}
}

// A movie that lay loose in a Library folder leaves the library's own folder:
// Silo scans that folder, not the one above it.
func TestLeavingALibraryFolderScansNothingAboveIt(t *testing.T) {
	w := newWorld(t)
	if err := os.MkdirAll(w.lib, 0o755); err != nil {
		t.Fatal(err)
	}
	srv, calls := fakeServer(t, "silo", "")
	l, _ := addSilo(t, w, srv.URL, tok)
	l.see(t.Context(), domain.Event{Kind: domain.EventTitleMoved, TitleID: &w.title, Data: map[string]any{"old_folder": w.lib}})
	l.Flush(t.Context())
	if got, want := scanPaths(t, calls()), []string{"/data/movies", "/data/movies/Arrival (2016)"}; !slices.Equal(got, want) {
		t.Fatalf("scans %v, want %v", got, want)
	}
}

// Renames a stop cut off are finished before anyone listens. They are told
// afterwards, all of them, and nothing from before that start.
func TestCatchUpTellsWhatTheStartFinished(t *testing.T) {
	w := newWorld(t)
	l, told := addEmby(t, w, Input{})
	dir := t.TempDir()
	add := func(n int, at time.Time) string {
		old := filepath.Join(dir, "Old "+strconv.Itoa(n))
		if err := w.s.AddEvent(t.Context(), &domain.Event{At: at, Kind: domain.EventRenamed, TitleID: &w.title, Summary: "x", Data: map[string]any{"old_folder": old}}); err != nil {
			t.Fatal(err)
		}
		return old
	}
	start := time.Now()
	before := add(0, start.Add(-time.Minute))
	for n := 1; n <= 501; n++ { // more than one page
		add(n, start)
	}
	l.CatchUp(t.Context(), start)
	l.Flush(t.Context())
	got := told()
	if _, ok := got[before]; ok || len(got) != 502 || got[filepath.Join(dir, "Old 1")] != Deleted || got[filepath.Join(dir, "Old 501")] != Deleted {
		t.Fatalf("told %d folders, want 502 without %s", len(got), before)
	}
}

// addEmby adds an Emby, which hears of every folder with its change, and
// returns what it was told in the last batch.
func addEmby(t *testing.T, w *world, in Input) (*Linker, func() map[string]string) {
	t.Helper()
	srv, calls := fakeServer(t, "emby", "")
	in.Name, in.Kind, in.URL, in.Token = "Emby", "emby", srv.URL, tok
	if _, err := Add(t.Context(), w.s, w.v, in, domain.System); err != nil {
		t.Fatal(err)
	}
	seen := 0
	return &Linker{Store: w.s, Vault: w.v, Delay: time.Hour}, func() map[string]string {
		t.Helper()
		out, cs := map[string]string{}, calls()
		for _, c := range cs[seen:] {
			var body struct {
				Updates []struct{ Path, UpdateType string }
			}
			if c.path != "/Library/Media/Updated" || json.Unmarshal([]byte(c.body), &body) != nil {
				continue
			}
			for _, u := range body.Updates {
				out[u.Path] = u.UpdateType
			}
		}
		seen = len(cs)
		return out
	}
}

func setKind(t *testing.T, w *world, kind string) {
	t.Helper()
	if err := w.s.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET kind = ? WHERE id = ?", kind, w.title)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
