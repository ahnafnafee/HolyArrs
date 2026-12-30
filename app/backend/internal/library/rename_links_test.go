package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A Library file can be a link into a streaming mount, and a movie folder can
// be a link to another place in the Library: both are still renamed.
func TestRenameFollowsLinks(t *testing.T) {
	const dir = "Dune - Part Two (2024)"
	for _, tc := range []struct {
		name string
		link func(lib, mount string) error
	}{
		{"file links to a mount", func(lib, mount string) error {
			from := filepath.Join(lib, dir, "movie.mkv")
			target := filepath.Join(mount, "movie.mkv")
			if err := os.Rename(from, target); err != nil {
				return err
			}
			return os.Symlink(target, from)
		}},
		{"folder links to another Library folder", func(lib, _ string) error {
			real := filepath.Join(lib, "real")
			if err := os.Rename(filepath.Join(lib, dir), real); err != nil {
				return err
			}
			return os.Symlink(real, filepath.Join(lib, dir))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, s, lf, id := renameWorld(t)
			ctx := context.Background()
			f := putFile(t, s, lf, id, dir+"/movie.mkv", "Dune.Part.Two.2024.1080p.BluRay-HOLYARRS", "imported")
			if err := tc.link(lf.Path, t.TempDir()); err != nil {
				t.Skip(err)
			}
			plan, err := PlanRename(ctx, s.Read(), []int64{id})
			if err != nil || len(plan) != 1 || plan[0].Skip != "" || plan[0].To == "" {
				t.Fatalf("plan %+v %v", plan, err)
			}
			if n, err := svc.ApplyRename(ctx, plan, 0, model.System); err != nil || n != 1 {
				t.Fatalf("renamed %d %v", n, err)
			}
			if got := fileRow(t, s, f.ID).RelativePath; got != plan[0].To {
				t.Fatalf("recorded as %q, want %q", got, plan[0].To)
			}
			if _, err := os.Stat(filepath.Join(lf.Path, filepath.FromSlash(plan[0].To))); err != nil {
				t.Fatal(err)
			}
		})
	}
}
