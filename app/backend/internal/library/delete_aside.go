package library

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// planWithAside puts back what a cut-off import moved aside before the title of
// p is removed, and plans again when that brought a file back. With its files
// deleted too, a copy whose place is taken goes with the clean-up, as before.
func (s *Service) planWithAside(ctx context.Context, p RemovePlan, c RemoveChoice, by domain.Actor) (RemovePlan, error) {
	back, err := s.putBackAside(ctx, p.TitleID, 0, !c.DeleteFiles, by)
	if err != nil || !back {
		return p, err
	}
	if p, _, err = planRemove(ctx, s.Store.Read(), p.TitleID, c, s.now()); err == nil && p.otherFolder(c) {
		err = ErrOtherFolder
	}
	return p, err
}

// putBackAside looks after the copies a cut-off import moved aside, before the
// Library lets go of a title (versionID 0) or of one Version. No row says where
// such a copy waits, and once the title is removed neither the next try nor the
// clean-up looks for it any more: the clean-up would delete what is often the
// only copy.
//
// A copy goes back to its place. With record, one that cannot is written down
// as a stuck hold, so Recently deleted lists it and the clean-up keeps it, and
// a folder somebody removed is not made again for it. It says whether anything
// changed. The caller holds the file lock.
func (s *Service) putBackAside(ctx context.Context, titleID, versionID int64, record bool, by domain.Actor) (bool, error) {
	db := s.Store.Read()
	vs, err := database.Select[mediafiles.Version](ctx, db, "versions", "title_id = ? AND ? IN (0, id) ORDER BY id", titleID, versionID)
	if err != nil {
		return false, err
	}
	changed := false
	for _, v := range vs {
		look := newAsideLook()
		var lf mediafiles.LibraryFolder
		if err := database.Get(ctx, db, "library_folders", v.LibraryFolderID, &lf); err != nil {
			return changed, err
		}
		if lf.LookOnly || importer.FolderThere(ctx, db, lf) != nil {
			continue // no import moves a copy there, or nobody can look
		}
		files, err := mediafiles.VersionFilePlaces(ctx, db, v.ID)
		if err != nil {
			return changed, err
		}
		for _, k := range files {
			place := filepath.Join(lf.Path, filepath.FromSlash(k.Path))
			fi, serr := os.Stat(place)
			// The Library has its file. A title that goes with its files kept
			// looks closer: a rescan may have read the size from the new copy.
			if serr == nil && fi.Size() == k.Size && (!record || versionID != 0) {
				continue
			}
			held, err := look.heldUnnamed(ctx, db, lf, k.Path)
			if unread := (*fs.PathError)(nil); errors.As(err, &unread) {
				if versionID != 0 { // its rows go too: nobody would know of the copy
					return changed, ErrFolderUnread
				}
				log.Printf("library: looking for a copy set aside: %v", err)
				continue // the clean-up empties nothing it can't read, and looks again
			}
			if err != nil {
				return changed, err
			}
			if held == "" || serr == nil && importer.SameContent(held, place, fi.Size()) {
				continue
			}
			// Another copy may fill its Slot by now: then this one is a spare.
			f, ok, err := mediafiles.FileMissedAt(ctx, db, lf.ID, k.Path)
			if err != nil {
				return changed, err
			}
			if !ok || f.VersionID != v.ID {
				continue
			}
			why := errors.New("its place is taken by another file")
			if _, lerr := os.Lstat(place); errors.Is(lerr, fs.ErrNotExist) {
				_, derr := os.Stat(filepath.Dir(place))
				switch {
				case record && errors.Is(derr, fs.ErrNotExist):
					why = errors.New("its folder is gone")
				case !importer.InsideReal(lf.Path, filepath.Dir(place)):
					why = errors.New("its folder leads out of the Library folder")
				default:
					why = moveFile(held, place)
				}
			}
			switch {
			case why == nil:
				err = s.setFileState(ctx, f, "present", by)
			case record:
				err = s.listAside(ctx, lf, f, held, why, by)
			default:
				continue
			}
			if err != nil {
				return changed, err
			}
			changed = true
		}
	}
	return changed, nil
}

// listAside writes down that the copy at held stays in the holding folder and
// why, so Recently deleted lists it and the clean-up keeps it.
func (s *Service) listAside(ctx context.Context, lf mediafiles.LibraryFolder, f mediafiles.File, held string, why error, by domain.Actor) error {
	v, err := database.Select[mediafiles.Version](ctx, s.Store.Read(), "versions", "id = ?", f.VersionID)
	if err != nil || len(v) == 0 {
		return errors.Join(err, errors.New("its Version is gone"))
	}
	im := &importer.Importer{Store: s.Store}
	if s.Live != nil {
		im.Live = s.Live
	}
	return im.RecordStuckHold(ctx, lf.Path, v[0].TitleID, f, held, why, by)
}

// asideLook keeps what looking for one Version's files has read: a season's
// files share their folders.
type asideLook struct {
	seen  map[string][]os.DirEntry
	named []string // held copies that have a row
}

func newAsideLook() *asideLook { return &asideLook{seen: map[string][]os.DirEntry{}} }

// heldUnnamed finds the newest copy of rel in the holding folder of lf that no
// row names. One that a row names was replaced or deleted the usual way.
func (l *asideLook) heldUnnamed(ctx context.Context, db database.Querier, lf mediafiles.LibraryFolder, rel string) (string, error) {
	hold := filepath.Join(lf.Path, importer.HoldingDir)
	in := func(dir string) ([]os.DirEntry, error) {
		ents, ok := l.seen[dir]
		if ok {
			return ents, nil
		}
		ents, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		l.seen[dir] = ents
		return ents, nil
	}
	days, err := in(hold)
	if err != nil {
		return "", err
	}
	var unread error
	for _, day := range slices.Backward(days) { // named by date: the newest first
		if !day.IsDir() {
			continue
		}
		at := filepath.Join(hold, day.Name(), filepath.FromSlash(rel))
		ents, err := in(filepath.Dir(at))
		if err != nil {
			unread = err // another day may still have it
			continue
		}
		best, newest := "", -1
		for _, e := range ents {
			n := 0
			if e.Name() != filepath.Base(at) {
				// The holding folder adds .1 to a name it already has.
				end, ok := strings.CutPrefix(e.Name(), filepath.Base(at)+".")
				if n, err = strconv.Atoi(end); !ok || err != nil {
					continue
				}
			}
			if e.IsDir() || n <= newest {
				continue
			}
			if l.named == nil {
				if l.named, err = mediafiles.HeldPathsIn(ctx, db, lf.ID, importer.HoldingDir+"/"); err != nil {
					return "", err
				}
			}
			p := filepath.Join(filepath.Dir(at), e.Name())
			if r, err := filepath.Rel(lf.Path, p); err != nil || slices.Contains(l.named, filepath.ToSlash(r)) {
				continue
			}
			best, newest = p, n
		}
		if best != "" {
			return best, nil
		}
	}
	return "", unread
}
