package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// followCaseRenames points the records of files whose name or folder on disk
// changed only in letter case at the name on disk, and updates files to
// match. A case-insensitive filesystem still finds the old name, so nothing
// changes there. write runs a change under the locks the rescan needs.
func (s *Service) followCaseRenames(ctx context.Context, lf mediafiles.LibraryFolder, files []mediafiles.File, write func(func() error) error, by domain.Actor) error {
	// Folder listings are read once: many missing files share their parents.
	dirs := map[string][]os.DirEntry{}
	for i, f := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(lf.Path, filepath.FromSlash(f.RelativePath))); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		to := caseMatch(lf.Path, f.RelativePath, dirs)
		if to == "" {
			continue
		}
		if err := write(func() error {
			cur, ok, err := s.unchangedFile(ctx, f, lf.ID)
			if err != nil || !ok {
				return err
			}
			files[i], err = s.followCaseRename(ctx, lf, cur, to, by)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// followCaseRename stores f's new path, unless another record has it. The
// Version's folder follows when the old folder is no longer on disk.
func (s *Service) followCaseRename(ctx context.Context, lf mediafiles.LibraryFolder, f mediafiles.File, to string, by domain.Actor) (mediafiles.File, error) {
	fi, err := os.Stat(filepath.Join(lf.Path, filepath.FromSlash(to)))
	if err != nil {
		return f, nil // moved again meanwhile: the rescan sees the old path
	}
	return mediafiles.FollowCaseRename(ctx, s.Store, f, lf.ID, to, fi.Size(), database.FormatTime(s.now()), ActorText(by), func(old, renamed string) bool {
		_, err := os.Stat(filepath.Join(lf.Path, filepath.FromSlash(old)))
		return renamed != old && strings.EqualFold(renamed, old) && errors.Is(err, os.ErrNotExist)
	})
}

// caseMatch is the path under root of the one file that differs from relative
// only in letter case, or "" when there is none or more than one.
func caseMatch(root, relative string, dirs map[string][]os.DirEntry) string {
	if !filepath.IsLocal(filepath.FromSlash(relative)) {
		return ""
	}
	dir := root
	parts := strings.Split(relative, "/")
	for i, part := range parts {
		if _, err := os.Lstat(filepath.Join(dir, part)); errors.Is(err, os.ErrNotExist) {
			ents, seen := dirs[dir]
			if !seen {
				if ents, err = os.ReadDir(dir); err != nil {
					return ""
				}
				dirs[dir] = ents
			}
			found := ""
			for _, e := range ents {
				if strings.EqualFold(e.Name(), part) {
					if found != "" {
						return ""
					}
					found = e.Name()
				}
			}
			if found == "" {
				return ""
			}
			parts[i] = found
		}
		dir = filepath.Join(dir, parts[i])
	}
	if fi, err := os.Stat(dir); err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	return strings.Join(parts, "/")
}
