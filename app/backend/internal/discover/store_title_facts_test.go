package discover

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The Library list size counts only the copies a title still has: a copy that
// was replaced or deleted stays as a row but is not summed.
func TestTitleFactsSizeSkipsReplaced(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ts, by := database.FormatTime(time.Now().UTC()), `{"kind":"system"}`
	var title int64
	err = s.Write(context.Background(), func(tx *sql.Tx) error {
		ex := func(q string, args ...any) int64 {
			res, err := tx.Exec(q, args...)
			if err != nil {
				t.Fatalf("%s: %v", q, err)
			}
			id, _ := res.LastInsertId()
			return id
		}
		lf := ex(`INSERT INTO library_folders (created_at, created_by, updated_at, updated_by, path, kind, label, health, same_disk_as) VALUES (?, ?, ?, ?, ?, 'movie', 'Movies', 'ok', '[]')`, ts, by, ts, by, t.TempDir())
		var rules int64
		if err := tx.QueryRow("SELECT min(id) FROM pick_rules").Scan(&rules); err != nil {
			return err
		}
		title = ex(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, state)
			VALUES (?, ?, ?, ?, 'movie', 'Size Movie', 'Size Movie', '{}', 'tmdb', 'by_hand', 'active')`, ts, by, ts, by)
		ver := ex(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main) VALUES (?, ?, ?, ?, ?, 'Main', ?, ?, 'Size Movie', 1)`, ts, by, ts, by, title, rules, lf)
		for name, st := range map[string]string{"big.mkv": "replaced", "small.mkv": "present", "gone.mkv": "gone"} {
			size := int64(1000)
			if st != "present" {
				size = 33000
			}
			ex(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, origin, placed_by, state) VALUES (?, ?, ?, ?, '[]', ?, ?, ?, ?, 'imported', 'copy', ?)`,
				ts, by, ts, by, ver, name, size, ts, st)
		}
		// The present file fills the movie's Slot, as an imported file does.
		item := ex(`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, kind) VALUES (?, ?, ?, ?, ?, 'movie')`, ts, by, ts, by, title)
		ex(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state, file_id)
			SELECT ?, ?, ?, ?, ?, ?, 'in_library', id FROM files WHERE relative_path = 'small.mkv'`, ts, by, ts, by, item, ver)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := WithTitleFacts(context.Background(), s.Read(), mediafiles.TitleSelection{})
	if err != nil {
		t.Fatal(err)
	}
	if got := factsOf(ctx).sizes[title]; got != 1000 {
		t.Fatalf("list size = %d; want 1000", got)
	}
}

// A show counts the resolutions of its present main episode files once each,
// lowest first; missing files, subtitles, unknown resolutions and movies do not.
func TestShowResolutionsCountPresentEpisodeFiles(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ts, by := database.FormatTime(time.Now().UTC()), `{"kind":"system"}`
	ids := map[string]int64{}
	err = s.Write(context.Background(), func(tx *sql.Tx) error {
		ex := func(q string, args ...any) int64 {
			res, err := tx.Exec(q, args...)
			if err != nil {
				t.Fatalf("%s: %v", q, err)
			}
			id, _ := res.LastInsertId()
			return id
		}
		var rules int64
		if err := tx.QueryRow("SELECT min(id) FROM pick_rules").Scan(&rules); err != nil {
			return err
		}
		for _, kind := range []string{"show", "movie", "empty"} {
			k := kind
			if k == "empty" {
				k = "show"
			}
			lf := ex(`INSERT INTO library_folders (created_at, created_by, updated_at, updated_by, path, kind, label, health, same_disk_as) VALUES (?, ?, ?, ?, ?, ?, ?, 'ok', '[]')`, ts, by, ts, by, t.TempDir(), k, kind)
			ids[kind] = ex(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, state)
				VALUES (?, ?, ?, ?, ?, ?, ?, '{}', 'tmdb', 'by_hand', 'active')`, ts, by, ts, by, k, kind, kind)
			ver := ex(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main) VALUES (?, ?, ?, ?, ?, 'Main', ?, ?, ?, 1)`, ts, by, ts, by, ids[kind], rules, lf, kind)
			files := map[string][3]string{}
			if kind == "show" {
				files = map[string][3]string{"e1": {`{"resolution":1080}`, "present", "main"}, "e2": {`{"resolution":1080}`, "present", "main"}, "e3": {`{"resolution":720}`, "present", "main"},
					"e4": {`{"resolution":2160}`, "missing", "main"}, "e5": {`{"resolution":480}`, "present", "subtitle"}, "e6": {`{}`, "present", "main"}}
			}
			if kind == "movie" {
				files["m"] = [3]string{`{"resolution":2160}`, "present", "main"}
			}
			for name, f := range files {
				ex(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, origin, placed_by, quality, state, role) VALUES (?, ?, ?, ?, '[]', ?, ?, 1, ?, 'imported', 'copy', ?, ?, ?)`,
					ts, by, ts, by, ver, name, ts, f[0], f[1], f[2])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := WithTitleFacts(context.Background(), s.Read(), mediafiles.TitleSelection{})
	if err != nil {
		t.Fatal(err)
	}
	if got := ShowResolutions(ctx, ids["show"]); got != nil {
		t.Fatalf("read before asked = %v; want none", got)
	}
	if err := WithShowResolutions(ctx, s.Read(), mediafiles.TitleSelection{}); err != nil {
		t.Fatal(err)
	}
	if got := ShowResolutions(ctx, ids["show"]); len(got) != 2 || got[0] != 720 || got[1] != 1080 {
		t.Fatalf("show resolutions = %v; want [720 1080]", got)
	}
	if got := ShowResolutions(ctx, ids["movie"]); got != nil {
		t.Fatalf("movie resolutions = %v; want none", got)
	}
	if got := ShowResolutions(ctx, ids["empty"]); got != nil {
		t.Fatalf("show without files = %v; want none", got)
	}
	if got := ShowResolutions(context.Background(), ids["show"]); got != nil {
		t.Fatalf("without facts = %v; want none", got)
	}
}

// The grid counts a title's extra copies: found videos on disk kept for
// being another copy. Left-alone, missing and other leftovers do not count.
func TestExtraCopiesCountCopiesOnly(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ts, by := database.FormatTime(time.Now().UTC()), `{"kind":"system"}`
	var id int64
	err = s.Write(context.Background(), func(tx *sql.Tx) error {
		ex := func(q string, args ...any) int64 {
			res, err := tx.Exec(q, args...)
			if err != nil {
				t.Fatalf("%s: %v", q, err)
			}
			n, _ := res.LastInsertId()
			return n
		}
		var rules int64
		if err := tx.QueryRow("SELECT min(id) FROM pick_rules").Scan(&rules); err != nil {
			return err
		}
		lf := ex(`INSERT INTO library_folders (created_at, created_by, updated_at, updated_by, path, kind, label, health, same_disk_as) VALUES (?, ?, ?, ?, ?, 'movie', 'm', 'ok', '[]')`, ts, by, ts, by, t.TempDir())
		id = ex(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, state)
			VALUES (?, ?, ?, ?, 'movie', 'm', 'm', '{}', 'tmdb', 'by_hand', 'active')`, ts, by, ts, by)
		ver := ex(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main) VALUES (?, ?, ?, ?, ?, 'Main', ?, ?, 'm', 1)`, ts, by, ts, by, id, rules, lf)
		for i, f := range []struct {
			reason, state string
			dismissed     int
		}{
			{"movie_has_file", "present", 0}, {"movie_more_than_one", "present", 0},
			{"movie_has_file", "present", 1}, {"movie_has_file", "missing", 0}, {"extra", "present", 0}, {"movie_copy_choice", "present", 0},
		} {
			ex(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, origin, placed_by, quality, state, role, leftover_reason, leftover_dismissed)
				VALUES (?, ?, ?, ?, '[]', ?, ?, 1, ?, 'found', 'none', '{}', ?, 'main', ?, ?)`, ts, by, ts, by, ver, fmt.Sprintf("m/%d.mkv", i), ts, f.state, f.reason, f.dismissed)
		}
		// The movie's own copy, though its row still says found.
		own := ex(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, origin, placed_by, quality, state, role, leftover_reason)
			VALUES (?, ?, ?, ?, '[]', ?, 'm/own.mkv', 1, ?, 'found', 'none', '{}', 'present', 'main', 'movie_has_file')`, ts, by, ts, by, ver, ts)
		item := ex(`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, kind, numbers, source_ids) VALUES (?, ?, ?, ?, ?, 'movie', '{}', '{}')`, ts, by, ts, by, id)
		ex(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state, file_id) VALUES (?, ?, ?, ?, ?, ?, 'in_library', ?)`, ts, by, ts, by, item, ver, own)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := WithTitleFacts(context.Background(), s.Read(), mediafiles.TitleSelection{})
	if err != nil {
		t.Fatal(err)
	}
	if err := WithShowResolutions(ctx, s.Read(), mediafiles.TitleSelection{}); err != nil {
		t.Fatal(err)
	}
	if got := ExtraCopies(ctx, id); got != 2 {
		t.Fatalf("extra copies = %d; want 2", got)
	}
}

// A show's grid row counts the Versions that have a present episode file in a
// Slot, so the "More than one copy" filter can match a show kept in HD and 4K.
func TestShowVersionsWithFilesCountsVersionsWithPresentFiles(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ts, by := database.FormatTime(time.Now().UTC()), `{"kind":"system"}`
	var id int64
	err = s.Write(context.Background(), func(tx *sql.Tx) error {
		ex := func(q string, args ...any) int64 {
			res, err := tx.Exec(q, args...)
			if err != nil {
				t.Fatalf("%s: %v", q, err)
			}
			n, _ := res.LastInsertId()
			return n
		}
		var rules int64
		if err := tx.QueryRow("SELECT min(id) FROM pick_rules").Scan(&rules); err != nil {
			return err
		}
		lf := ex(`INSERT INTO library_folders (created_at, created_by, updated_at, updated_by, path, kind, label, health, same_disk_as) VALUES (?, ?, ?, ?, ?, 'show', 's', 'ok', '[]')`, ts, by, ts, by, t.TempDir())
		id = ex(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, source_ids, metadata_source, why_added, state)
			VALUES (?, ?, ?, ?, 'show', 's', 's', '{}', 'tmdb', 'by_hand', 'active')`, ts, by, ts, by)
		item := ex(`INSERT INTO items (title_id,kind,keep_up_to_date,source_ids,created_at,created_by,updated_at,updated_by) VALUES (?,'episode',1,'{}',?,?,?,?)`, id, ts, by, ts, by)
		// HD and 4K with a present file each, and a third Version whose file is gone.
		for i, state := range []string{"present", "present", "missing"} {
			ver := ex(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 's', ?)`, ts, by, ts, by, id, fmt.Sprintf("v%d", i), rules, lf, i == 0)
			file := ex(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, origin, placed_by, quality, state, role)
				VALUES (?, ?, ?, ?, '[]', ?, ?, 1, ?, 'imported', 'none', '{}', ?, 'main')`, ts, by, ts, by, ver, fmt.Sprintf("s/%d.mkv", i), ts, state)
			ex(`INSERT INTO slots (item_id,version_id,state,file_id,created_at,created_by,updated_at,updated_by) VALUES (?,?,'in_library',?,?,?,?,?)`, item, ver, file, ts, by, ts, by)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := WithTitleFacts(context.Background(), s.Read(), mediafiles.TitleSelection{})
	if err != nil {
		t.Fatal(err)
	}
	if err := WithShowResolutions(ctx, s.Read(), mediafiles.TitleSelection{}); err != nil {
		t.Fatal(err)
	}
	if got := ShowVersionsWithFiles(ctx, id); got != 2 {
		t.Fatalf("versions with files = %d; want 2", got)
	}
}
