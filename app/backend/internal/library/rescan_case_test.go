package library

import (
	"context"
	"database/sql"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func skipUnlessCaseSensitive(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "A")); err == nil {
		t.Skip("case-insensitive filesystem")
	}
}

// A file whose name on disk differs from the recorded one only in letter
// case is the same file (#2057): a rescan follows it instead of leaving it
// missing forever.
func TestRescanFollowsCaseOnlyRename(t *testing.T) {
	skipUnlessCaseSensitive(t)
	for _, tc := range []struct {
		name   string
		folder bool // the title folder's case differs too
		title  bool // rescan from the title's page
		start  string
	}{
		{"file, library rescan", false, false, "present"},
		{"file already missing, title rescan", false, true, "missing"},
		{"folder and file, library rescan", true, false, "present"},
		{"folder and file, title rescan", true, true, "missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := open(t)
			lf := addFolder(t, s)
			adoptTree(t, lf.Path)
			svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
			ctx := context.Background()
			res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Dune - Part Two (2024)", TMDB: "693134"}}, domain.System)
			if err != nil || res[0].TitleID == 0 {
				t.Fatalf("%+v %v", res, err)
			}
			files, err := database.Select[mediafiles.File](ctx, s.Read(), "files", "state = 'present'")
			if err != nil || len(files) != 1 {
				t.Fatalf("files %d %v", len(files), err)
			}
			f := files[0]
			top, rest, _ := strings.Cut(f.RelativePath, "/")
			want := path.Join(path.Dir(f.RelativePath), strings.ToLower(path.Base(rest)))
			if want == f.RelativePath {
				t.Fatalf("nothing to rename in %q", want)
			}
			if err := os.Rename(filepath.Join(lf.Path, top, rest), filepath.Join(lf.Path, filepath.FromSlash(want))); err != nil {
				t.Fatal(err)
			}
			wantTop := top
			if tc.folder {
				wantTop = strings.ToUpper(top)
				if err := os.Rename(filepath.Join(lf.Path, top), filepath.Join(lf.Path, wantTop)); err != nil {
					t.Fatal(err)
				}
				want = wantTop + strings.TrimPrefix(want, top)
			}
			// As reported: the file on disk is another size than recorded.
			if err := os.WriteFile(filepath.Join(lf.Path, filepath.FromSlash(want)), []byte("a different, longer file"), 0o644); err != nil {
				t.Fatal(err)
			}
			if tc.start == "missing" {
				if err := svc.setFileState(ctx, f, "missing", domain.System); err != nil {
					t.Fatal(err)
				}
			}
			if tc.title {
				_, err = svc.RescanTitle(ctx, res[0].TitleID, domain.System)
			} else {
				_, err = svc.Rescan(ctx, domain.System)
			}
			if err != nil {
				t.Fatal(err)
			}
			after, err := database.Select[mediafiles.File](ctx, s.Read(), "files", "1 = 1")
			if err != nil || len(after) != 1 {
				t.Fatalf("one file row: %d %v", len(after), err)
			}
			if after[0].ID != f.ID || after[0].RelativePath != want || after[0].State != "present" || after[0].Size != 24 {
				t.Fatalf("got %d %q %s size %d, want %d %q present", after[0].ID, after[0].RelativePath, after[0].State, after[0].Size, f.ID, want)
			}
			var folder string
			if err := s.Read().QueryRow("SELECT folder_name FROM versions WHERE id = ?", f.VersionID).Scan(&folder); err != nil || folder != wantTop {
				t.Fatalf("folder_name %q want %q %v", folder, wantTop, err)
			}
		})
	}
}

// Two files on disk that both differ only in case are not guessed between.
func TestCaseMatch(t *testing.T) {
	skipUnlessCaseSensitive(t)
	root := t.TempDir()
	write := func(rel string) {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Movie/example.mkv")
	write("Movie/two.mkv")
	write("Movie/TWO.mkv")
	for rel, want := range map[string]string{
		"movie/Example.mkv": "Movie/example.mkv",
		"Movie/Two.mkv":     "",
		"Movie/other.mkv":   "",
		"Movie":             "", // a folder is not a file
		"../x.mkv":          "",
	} {
		if got := caseMatch(root, rel, map[string][]os.DirEntry{}); got != want {
			t.Errorf("%q: got %q, want %q", rel, got, want)
		}
	}
}

// A name another record already has is not taken over.
func TestRescanCaseLeavesAnotherRecordsFile(t *testing.T) {
	skipUnlessCaseSensitive(t)
	s := open(t)
	lf := addFolder(t, s)
	adoptTree(t, lf.Path)
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	ctx := context.Background()
	if _, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Dune - Part Two (2024)", TMDB: "693134"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	var rel string
	if err := s.Read().QueryRow("SELECT relative_path FROM files WHERE state = 'present'").Scan(&rel); err != nil {
		t.Fatal(err)
	}
	other := path.Join(path.Dir(rel), strings.ToLower(path.Base(rel)))
	if err := os.Rename(filepath.Join(lf.Path, filepath.FromSlash(rel)), filepath.Join(lf.Path, filepath.FromSlash(other))); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, origin, placed_by)
			SELECT created_at, created_by, updated_at, updated_by, '[]', version_id, ?, size, added_at, 'adopted', 'none' FROM files`, other)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.Read().QueryRow("SELECT count(*) FROM files WHERE relative_path = ? AND state = 'missing'", rel).Scan(&n); err != nil || n != 1 {
		t.Fatalf("old record: %d %v", n, err)
	}
}

// Music: an artist folder and a track renamed only in case keep their
// records and tracks, and nothing is recorded as found.
func TestRescanMusicFollowsCaseOnlyRename(t *testing.T) {
	skipUnlessCaseSensitive(t)
	svc, s, _, lf := musicService(t)
	ctx := context.Background()
	labMusicFolder(t, lf.Path)
	if _, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist}}, domain.System); err != nil {
		t.Fatal(err)
	}
	// A first rescan records what the adopt left as found, so the second sees only the rename.
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	before := caseRows(t, s)
	track := filepath.Join(lf.Path, "Lab Band", "Lab Band - Middle (2018)", "01 - Song m1.mp3")
	if err := os.Rename(track, filepath.Join(filepath.Dir(track), "01 - song M1.mp3")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(lf.Path, "Lab Band"), filepath.Join(lf.Path, "LAB BAND")); err != nil {
		t.Fatal(err)
	}
	r, err := svc.Rescan(ctx, domain.System)
	if err != nil || r.Missing != 0 || r.Found != 0 || r.Unreachable != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	after := caseRows(t, s)
	if len(after) != len(before) {
		t.Fatalf("%d rows, want %d", len(after), len(before))
	}
	for id, b := range before {
		a := after[id]
		want := "LAB BAND" + strings.TrimPrefix(b.path, "Lab Band")
		want = strings.Replace(want, "01 - Song m1.mp3", "01 - song M1.mp3", 1)
		if a.path != want || a.state != "present" || a.slots != b.slots {
			t.Errorf("file %d: %+v, want %q present %s", id, a, want, b.slots)
		}
	}
	var folder string
	_ = s.Read().QueryRow("SELECT folder_name FROM versions WHERE library_folder_id = ?", lf.ID).Scan(&folder)
	if folder != "LAB BAND" {
		t.Errorf("folder_name %q", folder)
	}
}

type caseRow struct{ path, state, slots string }

func caseRows(t *testing.T, s *database.Store) map[int64]caseRow {
	t.Helper()
	rows, err := s.Read().Query("SELECT id, relative_path, state, slot_ids FROM files")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[int64]caseRow{}
	for rows.Next() {
		var id int64
		var r caseRow
		if err := rows.Scan(&id, &r.path, &r.state, &r.slots); err != nil {
			t.Fatal(err)
		}
		out[id] = r
	}
	return out
}
