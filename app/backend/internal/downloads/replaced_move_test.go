package downloads

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

const replRoot = "/lib/movies"

// replacedDownload is an imported qBittorrent torrent that placed paths in
// the Library, on a Downloader set to move it to "holyarrs-old" once its
// files are replaced.
func replacedDownload(t *testing.T, paths ...string) (*world, *Manager, int64, *moveEngine) {
	t.Helper()
	w, m, id, eng := seededDownload(t, "qbittorrent", `{}`, Job{Detail: "uploading"})
	if err := execSQL(w, `UPDATE downloaders SET after_import = 'leave', category_after_replace = 'holyarrs-old'`); err != nil {
		t.Fatal(err)
	}
	if err := execSQL(w, fmt.Sprintf(`UPDATE imports SET plan = '%s' WHERE download_id = %d`, planOf(paths...), id)); err != nil {
		t.Fatal(err)
	}
	me := &moveEngine{seedEngine: eng}
	m.Engine = func(domain.Downloader) (Engine, error) { return me, nil }
	m.Forget(w.download(t, id).DownloaderID)
	return w, m, id, me
}

func planOf(rels ...string) string {
	var steps []string
	for _, r := range rels {
		steps = append(steps, fmt.Sprintf(`{"source_file":"/data/x/%s","target_path":"%s/%s","method":"hardlink"}`, r, replRoot, r))
	}
	return "[" + strings.Join(steps, ",") + "]"
}

// libraryFile adds a Library file at rel in the given state.
func libraryFile(t *testing.T, w *world, rel, state string) {
	t.Helper()
	q := fmt.Sprintf(`INSERT INTO files (slot_ids, version_id, relative_path, added_at, origin, placed_by, state, created_at, created_by, updated_at, updated_by)
		SELECT '[]', id, '%s', '2026-01-01T00:00:00Z', 'imported', 'hardlink', '%s', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}' FROM versions LIMIT 1`, rel, state)
	if err := execSQL(w, q); err != nil {
		t.Fatal(err)
	}
}

// laterImport records that another download placed rels again (a same-name upgrade).
func laterImport(t *testing.T, w *world, id int64, rels ...string) {
	t.Helper()
	for _, q := range []string{
		`CREATE TEMP TABLE d2 AS SELECT * FROM downloads WHERE id = ` + fmt.Sprint(id),
		`UPDATE d2 SET id = 9999, external_id = '` + strings.Repeat("c", 40) + `'`,
		`INSERT INTO downloads SELECT * FROM d2`,
		fmt.Sprintf(`INSERT INTO imports (download_id, state, plan, from_path, kind, mode, created_at, created_by, updated_at, updated_by)
			VALUES (9999, 'done', '%s', '/data/y', 'movie', 'auto', '2026-02-01T00:00:00Z', '{}', '2026-02-01T00:00:00Z', '{}')`, planOf(rels...)),
	} {
		if err := execSQL(w, q); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMoveReplacedMovesOnceWithHistory(t *testing.T) {
	w, m, id, e := replacedDownload(t, "Dune (2024)/Dune.mkv")
	m.MoveReplaced(context.Background(), replRoot, "Dune (2024)/Dune.mkv")
	if len(e.moves) != 1 || e.moves[0] != hash+"|holyarrs-old" {
		t.Fatalf("moves %v", e.moves)
	}
	if countEvents(t, w, "download_changed", id) != 1 {
		t.Fatal("no History line")
	}
	m.MoveReplaced(context.Background(), replRoot, "Dune (2024)/Dune.mkv")
	if len(e.moves) != 1 {
		t.Fatalf("moved again: %v", e.moves)
	}
}

func TestMoveReplacedNothingToDo(t *testing.T) {
	for name, c := range map[string]struct{ q, rel string }{
		"setting off":            {`UPDATE downloaders SET category_after_replace = ''`, "Dune (2024)/Dune.mkv"},
		"renamed since import":   {"", "Dune (2024)/Dune 2024.mkv"},
		"read-only Downloader":   {`UPDATE downloaders SET writable = 0`, "Dune (2024)/Dune.mkv"},
		"paused Downloader":      {`UPDATE downloaders SET state = 'disabled'`, "Dune (2024)/Dune.mkv"},
		"removed Downloader":     {`UPDATE downloaders SET removed = 1`, "Dune (2024)/Dune.mkv"},
		"import not finished":    {`UPDATE imports SET state = 'failed'`, "Dune (2024)/Dune.mkv"},
		"empty path from a hook": {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w, m, id, e := replacedDownload(t, "Dune (2024)/Dune.mkv")
			if c.q != "" {
				if err := execSQL(w, c.q); err != nil {
					t.Fatal(err)
				}
				m.Forget(w.download(t, id).DownloaderID)
			}
			m.MoveReplaced(context.Background(), replRoot, c.rel)
			if len(e.moves) != 0 || countEvents(t, w, "download_not_moved", id) != 0 {
				t.Fatalf("moves %v", e.moves)
			}
		})
	}
}

// A season pack moves only once none of its episodes is still in the Library.
func TestMoveReplacedWaitsForWholePack(t *testing.T) {
	w, m, _, e := replacedDownload(t, "Show/S01E01.mkv", "Show/S01E02.mkv")
	libraryFile(t, w, "Show/S01E02.mkv", "present")
	m.MoveReplaced(context.Background(), replRoot, "Show/S01E01.mkv")
	if len(e.moves) != 0 {
		t.Fatalf("moved a pack still giving an episode: %v", e.moves)
	}
	if err := execSQL(w, `UPDATE files SET state = 'replaced', relative_path = 'Show/S01E02.mkv#replaced-1'`); err != nil {
		t.Fatal(err)
	}
	m.MoveReplaced(context.Background(), replRoot, "Show/S01E02.mkv")
	if len(e.moves) != 1 {
		t.Fatalf("moves %v", e.moves)
	}
}

// An episode replaced in place by a file of the same name belongs to the
// newer download, so the pack moves.
func TestMoveReplacedSameNameUpgrade(t *testing.T) {
	w, m, id, e := replacedDownload(t, "Show/S01E01.mkv", "Show/S01E02.mkv")
	libraryFile(t, w, "Show/S01E02.mkv", "present")
	laterImport(t, w, id, "Show/S01E02.mkv")
	m.MoveReplaced(context.Background(), replRoot, "Show/S01E01.mkv")
	if len(e.moves) != 1 || e.moves[0] != hash+"|holyarrs-old" {
		t.Fatalf("moves %v", e.moves)
	}
}

// The newest download that placed the path is the one that moves: an older
// copy replaced in place twice moves the middle torrent, not the first.
func TestMoveReplacedPicksNewestPlacer(t *testing.T) {
	w, m, id, e := replacedDownload(t, "Dune (2024)/Dune.mkv")
	laterImport(t, w, id, "Dune (2024)/Dune.mkv")
	m.MoveReplaced(context.Background(), replRoot, "Dune (2024)/Dune.mkv")
	if len(e.moves) != 1 || e.moves[0] != strings.Repeat("c", 40)+"|holyarrs-old" {
		t.Fatalf("moves %v", e.moves)
	}
}

func TestMoveReplacedKeepsOutsideCategory(t *testing.T) {
	w, m, id, e := replacedDownload(t, "Dune (2024)/Dune.mkv")
	e.jobs[0].Category = "seed-forever"
	m.MoveReplaced(context.Background(), replRoot, "Dune (2024)/Dune.mkv")
	if len(e.moves) != 0 || countEvents(t, w, "download_not_moved", id) != 0 {
		t.Fatalf("moves %v", e.moves)
	}
}

func TestMoveReplacedGoneTorrentIsQuiet(t *testing.T) {
	w, m, id, e := replacedDownload(t, "Dune (2024)/Dune.mkv")
	e.err = ErrNotFound
	m.MoveReplaced(context.Background(), replRoot, "Dune (2024)/Dune.mkv")
	if countEvents(t, w, "download_not_moved", id) != 0 || countEvents(t, w, "download_changed", id) != 0 {
		t.Fatal("a gone torrent wrote a History line")
	}
	e.err = nil
	m.MoveReplaced(context.Background(), replRoot, "Dune (2024)/Dune.mkv")
	if len(e.moves) != 0 {
		t.Fatalf("a gone torrent is tried again: %v", e.moves)
	}
}

func TestMoveReplacedFailureTriesAgain(t *testing.T) {
	w, m, id, e := replacedDownload(t, "Dune (2024)/Dune.mkv")
	e.err = errors.New("the Downloader answered HTTP 500")
	m.MoveReplaced(context.Background(), replRoot, "Dune (2024)/Dune.mkv")
	if countEvents(t, w, "download_not_moved", id) != 1 {
		t.Fatal("no warning line")
	}
	e.err = nil
	m.MoveReplaced(context.Background(), replRoot, "Dune (2024)/Dune.mkv")
	if len(e.moves) != 1 {
		t.Fatalf("moves %v", e.moves)
	}
}

func TestReplacedCategorySettings(t *testing.T) {
	d := domain.Downloader{Adapter: "qbittorrent", Category: "holyarrs", CategoryShows: "tv"}
	for _, c := range []struct {
		adapter, cat string
		want         error
	}{
		{"qbittorrent", "holyarrs-old", nil},
		{"qbittorrent", "", nil},
		{"qbittorrent", "HolyArrs", ErrAfterImportSame},
		{"qbittorrent", "tv", ErrAfterImportSame},
		{"transmission", "old", ErrAfterImportCategory},
		{"sabnzbd", "old", ErrAfterImportCategory},
	} {
		x := d
		x.Adapter = c.adapter
		cat := c.cat
		err := fill(Input{Name: "q", CategoryAfterReplace: &cat}, &x, false)
		if c.want == nil && err != nil || c.want != nil && !errors.Is(err, c.want) {
			t.Fatalf("%s %q: %v", c.adapter, c.cat, err)
		}
		if err == nil && x.CategoryAfterReplace != c.cat {
			t.Fatalf("stored %q", x.CategoryAfterReplace)
		}
	}
	x := d
	x.CategoryAfterReplace = "holyarrs-old"
	if got := strings.Join(x.Categories(), ","); got != "holyarrs,tv,holyarrs-old" {
		t.Fatalf("categories %s", got)
	}
}

// A refused category is the caller's mistake: 400 with the reason, not 500.
func TestAfterImportCategoryRefusalIsBadRequest(t *testing.T) {
	for _, err := range []error{ErrAfterImportSame, ErrAfterImportCategory} {
		rec := httptest.NewRecorder()
		downloaderError(rec, err)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), err.Error()) {
			t.Fatalf("%v: %d %s", err, rec.Code, rec.Body.String())
		}
	}
}

// A torrent still downloading keeps its category when an episode it gave is replaced.
func TestMoveReplacedWaitsForTheRestOfThePack(t *testing.T) {
	w, m, id, e := replacedDownload(t, "Dune (2024)/Dune.mkv")
	w.exec(t, "UPDATE downloads SET state = 'downloading', slot_ids = '[1, 999]' WHERE id = ?", id)
	m.MoveReplaced(context.Background(), replRoot, "Dune (2024)/Dune.mkv")
	if len(e.moves) != 0 {
		t.Fatalf("moved while downloading: %v", e.moves)
	}
	w.exec(t, "UPDATE downloads SET state = 'finished' WHERE id = ?", id)
	m.MoveReplaced(context.Background(), replRoot, "Dune (2024)/Dune.mkv")
	if len(e.moves) != 1 {
		t.Fatalf("moves %v", e.moves)
	}
}
