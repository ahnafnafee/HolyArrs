package library

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// AnotherVersion marks the scanned folder c, whose match is the title id
// already in the Library from another Library folder, to come in as another
// Version of it. A loose file, or a title with a Version in lf already,
// stays in_library.
func AnotherVersion(ctx context.Context, db Reader, c *AdoptCandidate, lf mediafiles.LibraryFolder, id int64, kind string) {
	c.Status, c.Why, c.TitleID = "in_library", "this "+kind+" is already in the Library in another folder", id
	vs, err := database.Select[mediafiles.Version](ctx, db, "versions", "title_id = ? ORDER BY id", id)
	if err != nil || c.Loose {
		return
	}
	label := cmp.Or(lf.Label, filepath.Base(lf.Path))
	if lf.DefaultPickRules != nil {
		var pr mediafiles.PickRules
		if database.Get(ctx, db, "pick_rules", *lf.DefaultPickRules, &pr) == nil && strings.EqualFold(pr.Name, mediafiles.FourKName) {
			label = mediafiles.FourKName
		}
	}
	for _, v := range vs {
		if v.LibraryFolderID == lf.ID {
			c.Why = "this " + kind + " already has a Version in this Library folder"
			return
		}
		if strings.EqualFold(v.Label, label) {
			label = cmp.Or(lf.Label, filepath.Base(lf.Path)) // a third folder on 4K Pick rules
		}
	}
	c.Status, c.Version = "version", label
	c.Why = fmt.Sprintf("this %s is already in the Library in another folder; adopting brings this folder in as its %s Version", kind, label)
}

// AdoptVersion brings folder in lf in as another Version of the title id,
// as AnotherVersion marked it, and links the files in it as a rescan does.
// Nothing on disk changes. A title AnotherVersion leaves in_library is an
// AlreadyAddedError, as adding it again would be.
func (s *Service) AdoptVersion(ctx context.Context, lf mediafiles.LibraryFolder, id int64, folder string, by domain.Actor) error {
	c := AdoptCandidate{Folder: folder}
	AnotherVersion(ctx, s.Store.Read(), &c, lf, id, "title")
	if c.Status != "version" {
		return &AlreadyAddedError{TitleID: id}
	}
	var rules int64
	if lf.DefaultPickRules != nil {
		rules = *lf.DefaultPickRules
	}
	v, err := AddVersion(ctx, s.Store, id, VersionInput{Label: c.Version, LibraryFolderID: lf.ID, FolderName: folder, ExistingFolder: true, PickRulesID: rules},
		s.DownloadFolders(ctx), s.now(), by)
	if err != nil {
		return err
	}
	var t mediafiles.Title
	if database.Get(ctx, s.Store.Read(), "titles", id, &t) == nil {
		s.VersionEvent(ctx, t, "Added the "+v.Label+" Version", v, by)
	}
	_, err = s.RescanTitle(ctx, id, by)
	return err
}

// folderInLibrary is the movie a folder of c brings in when it is in the
// Library already (0: it is not). A folder already in the Library (an import
// run again after a restart) counts as brought in, so its title is followed
// too; a movie in the Library from another Library folder gets this folder
// as another Version.
func (s *Service) folderInLibrary(ctx context.Context, lf mediafiles.LibraryFolder, c AdoptChoice, by domain.Actor) (int64, error) {
	if id, err := FolderTaken(ctx, s.Store.Read(), lf, c.Folder); err != nil || id != 0 {
		return id, err
	}
	id, err := TitleByTMDB(ctx, s.Store.Read(), c.TMDB)
	if err != nil || id == 0 {
		return id, err
	}
	return id, s.AdoptVersion(ctx, lf, id, c.Folder, by)
}
