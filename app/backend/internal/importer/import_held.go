package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// putBackHeld brings a movie's old copy back to its spot when an earlier run,
// cut short, had set it aside at recorded and this run places nothing over
// it. It never replaces a file: when the old copy cannot come back it returns
// where the copy waits and why, for the caller to record as a stuck hold.
//
// A spot that is taken needs care, because the old copy's record names that
// path either way. A file there with the size and content of the held copy may
// be the old copy itself, and both stay as they are. Any other file is not, so
// the held one is stuck. The size in the Library only counts when the held copy
// cannot be read: a rescan may have read it from the new file.
func putBackHeld(recorded, spot string, old mediafiles.File) (string, error) {
	if recorded == "" {
		return "", nil
	}
	held := heldFrom([]string{recorded}, old.RelativePath)
	if held == "" {
		return "", nil // not there any more, or another file's place
	}
	_, err := os.Lstat(spot)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := moveFile(held, spot); err != nil {
			return held, err
		}
		return "", nil
	case err != nil:
		return held, err
	}
	// Stat, not Lstat: a link counts with the size of its film, as in the Library.
	if at, err := os.Stat(spot); err == nil {
		same := at.Size() == old.Size
		if fi, err := os.Stat(held); err == nil {
			same = at.Size() == fi.Size() && sameContent(held, spot, at.Size())
		}
		if same {
			return "", nil
		}
	}
	return held, fmt.Errorf("its place %s is taken by another file", spot)
}

// carryHeld keeps the place of an old copy that an earlier run set aside in
// the results this run is about to save. The import row is the only record of
// it, and the run can still stop before it gets to the old copy, such as when
// the Library folder is not there.
func carryHeld(results []mediafiles.PlaceResult, recorded string) []mediafiles.PlaceResult {
	if recorded == "" {
		return results
	}
	if len(results) == 0 {
		results = append(results, mediafiles.PlaceResult{Outcome: "pending", PlacedBy: "none"})
	}
	results[0].HeldAside = recorded
	return results
}

// carryAllHeld is carryHeld for the old copies of a show or album import.
func carryAllHeld(results []mediafiles.PlaceResult, recorded []string) []mediafiles.PlaceResult {
	if len(recorded) == 0 {
		return results
	}
	if len(results) == 0 {
		results = append(results, mediafiles.PlaceResult{Outcome: "pending", PlacedBy: "none"})
	}
	results[0].HeldAsideMore = recorded
	return results
}

// setAsideBefore are the old copies the earlier try of a show or album import set
// aside.
func setAsideBefore(prior []mediafiles.Import) []string {
	held := []string{}
	for _, imp := range prior {
		for _, r := range imp.Result {
			if r.HeldAside != "" {
				held = append(held, r.HeldAside)
			}
			held = append(held, r.HeldAsideMore...)
		}
	}
	return held
}

// copyAside says a copy of the title may wait in the holding folder while the
// Library still names its old place: an import, one by hand too, was cut off
// after it set that copy aside. Every Version counts, and a file its Slot let go
// of since. It asks the disk, not the imports: an import by hand leaves no row
// when it is cut off, and finding the other rows reads all imports ever made.
func copyAside(ctx context.Context, db *sql.DB, titleID int64) bool {
	vers, err := database.Select[mediafiles.Version](ctx, db, "versions", "title_id = ?", titleID)
	for _, v := range vers {
		root, rerr := mediafiles.LibraryPathOfVersion(ctx, db, v.ID)
		files, ferr := mediafiles.VersionRescanFiles(ctx, db, v.ID)
		if rerr != nil || ferr != nil {
			return true
		}
		for _, f := range files {
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(f.RelativePath))); err == nil || f.Role != "main" {
				continue
			}
			aside := onlyOwnEntries(root) // the drive may be away: nobody can tell
			_ = filepath.WalkDir(filepath.Join(root, HoldingDir), func(p string, e fs.DirEntry, err error) error {
				unread := err != nil && !errors.Is(err, fs.ErrNotExist) // nobody can tell either
				if unread || err == nil && !e.IsDir() && heldFrom([]string{p}, path.Base(f.RelativePath)) != "" {
					aside = true
					return fs.SkipAll
				}
				return nil
			})
			if aside {
				return true
			}
		}
	}
	return err != nil
}
