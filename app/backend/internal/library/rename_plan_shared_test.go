package library

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// A movie never moves into a folder another movie holds, in any case, even
// when that movie is not part of the rename. A removed movie holds nothing.
func TestRenameMovieFolderHeldByAnother(t *testing.T) {
	for _, c := range []struct {
		name, title, held, state string
		kept                     bool
	}{
		{"same name", "Movie 01", "Movie 01 (2022)", "active", true},
		{"other case", "Movie 01", "mOVIE 01 (2022)", "active", true},
		{"other case with an accent", "Épée", "épée (2022)", "active", true},
		{"free", "Movie 01", "Movie 01 (2021)", "active", false},
		{"removed movie", "Movie 01", "Movie 01 (2022)", "removed", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := open(t)
			seedMovingMoviesAndShows(t, s, t.TempDir(), t.TempDir(), 2)
			var id int64
			if err := s.Write(context.Background(), func(tx *sql.Tx) error {
				if err := tx.QueryRow("SELECT id FROM titles WHERE name = 'Movie 01'").Scan(&id); err != nil {
					return err
				}
				for _, q := range [][]any{
					{"UPDATE titles SET name = ? WHERE id = ?", c.title, id},
					{"UPDATE versions SET folder_name = ? WHERE folder_name = 'old-movie-02'", c.held},
					{"UPDATE titles SET state = ? WHERE name = 'Movie 02'", c.state},
				} {
					if _, err := tx.Exec(q[0].(string), q[1:]...); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			for _, ids := range [][]int64{nil, {id}} {
				for _, shows := range []bool{false, true} {
					plan, err := PlanRenameWith(context.Background(), s.Read(), ids, shows)
					if err != nil {
						t.Fatal(err)
					}
					for _, st := range plan {
						if st.TitleID == id && strings.Contains(st.FolderKept, "already uses the folder") != c.kept {
							t.Errorf("ids %v shows %v: %+v", ids, shows, st)
						}
					}
				}
			}
		})
	}
}

// failingReader fails the query that reads every Version's folder.
type failingReader struct{ Reader }

func (r failingReader) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	if strings.Contains(q, "v.folder_name != ''") {
		return nil, errors.New("disk I/O error")
	}
	return r.Reader.QueryContext(ctx, q, args...)
}

// When the folders in use cannot be read the preview fails: it never shows a
// move it could not check.
func TestRenameFailsWhenFoldersInUseCannotBeRead(t *testing.T) {
	s := open(t)
	seedMovingMoviesAndShows(t, s, t.TempDir(), t.TempDir(), 2)
	for _, shows := range []bool{false, true} {
		if plan, err := PlanRenameWith(context.Background(), failingReader{s.Read()}, nil, shows); err == nil {
			t.Errorf("shows %v: planned %d steps without checking", shows, len(plan))
		}
	}
}

// The remembered check gives importer.InsideReal's answer for every path,
// whichever is asked first.
func TestPlanInsideRealMatchesImporter(t *testing.T) {
	base := t.TempDir()
	root, out := filepath.Join(base, "lib"), filepath.Join(base, "out")
	for _, d := range []string{filepath.Join(root, "a", "b"), filepath.Join(out, "x")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	paths := []string{root, base, out, root + "x", filepath.Join(out, "x"), filepath.Join(root, "file"), filepath.Join(root, "file", "in"),
		filepath.Join(root, "a"), filepath.Join(root, "a", "b"), filepath.Join(root, "a", "new", "deep"), filepath.Join(root, "new")}
	for link, to := range map[string]string{"away": out, "in": filepath.Join(root, "a"), "broken": filepath.Join(base, "gone"), "up": base} {
		if err := os.Symlink(to, filepath.Join(root, link)); err != nil {
			t.Skip("no links here: ", err)
		}
		paths = append(paths, filepath.Join(root, link), filepath.Join(root, link, "x"), filepath.Join(root, link, "new", "deep"))
	}
	linked := filepath.Join(base, "linked")
	if err := os.Symlink(root, linked); err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{root, root + string(filepath.Separator), linked, filepath.Join(base, "no-root")} {
		all := append([]string{filepath.Join(r, "a", "b"), filepath.Join(r, "away", "x"), filepath.Join(r, "new")}, paths...)
		shared := &planRows{}
		for i := len(all) - 1; i >= 0; i-- {
			want := importer.InsideReal(r, all[i])
			if got := shared.insideReal(r, all[i]); got != want {
				t.Errorf("root %s, %s: %v, want %v", r, all[i], got, want)
			}
			if got := (&planRows{}).insideReal(r, all[i]); got != want {
				t.Errorf("alone, root %s, %s: %v, want %v", r, all[i], got, want)
			}
		}
	}
}
