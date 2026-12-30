package library

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// ErrNotACut says a leftover cannot become its own Version: it is not a
// found movie video in the folder of one of the title's Versions.
var ErrNotACut = errors.New("only a leftover movie video in this movie's folder can become its own Version")

// LeftoverVersion makes a leftover video of a movie its own Version (#1790):
// two cuts kept in one folder, as Jellyfin reads them. The new Version
// shares the folder; both then own only their own file. Nothing on disk
// moves. When the Version the file was left on has no copy and exactly one
// other cut is left, that cut is linked to it, so one click settles both.
func (s *Service) LeftoverVersion(ctx context.Context, titleID, fileID int64, label string, by domain.Actor) (mediafiles.Version, error) {
	var v mediafiles.Version
	var t mediafiles.Title
	if err := mediafiles.LoadTitle(ctx, s.Store.Read(), titleID, &t); err != nil {
		return v, err
	}
	var f mediafiles.File
	if err := mediafiles.LoadFile(ctx, s.Store.Read(), fileID, &f); err != nil {
		return v, ErrNoSuchFile
	}
	from, err := versionOf(ctx, s.Store.Read(), titleID, f.VersionID)
	if err != nil {
		return v, ErrNoSuchFile
	}
	if t.Kind != "movie" || f.Origin != "found" || f.State != "present" || len(f.SlotIDs) > 0 || f.Protected ||
		from.FolderName == "" || !strings.HasPrefix(f.RelativePath, from.FolderName+"/") || movieExtraIn(from.FolderName, strings.TrimPrefix(f.RelativePath, from.FolderName+"/")) {
		return v, ErrNotACut
	}
	name := strings.TrimSuffix(path.Base(f.RelativePath), path.Ext(f.RelativePath))
	if strings.TrimSpace(label) == "" {
		label = CutName(name)
	}
	// The Version asks for what a release name can say; the file keeps the
	// wording of a tag that says it.
	edition, confirmed := releasename.KnownEdition(importer.ParsedEdition(name)), ""
	if edition == "" {
		edition = strings.TrimSpace(label)
		confirmed = edition
	}
	v, err = AddVersion(ctx, s.Store, titleID, VersionInput{Label: label, LibraryFolderID: from.LibraryFolderID, PickRulesID: from.PickRulesID,
		Edition: edition, AudioLanguages: []string{}, SharedWith: from.ID}, s.DownloadFolders(ctx), s.now(), by)
	if err != nil {
		return v, err
	}
	unlock := s.Store.LockFiles()
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		return mediafiles.MoveFoundNoteTx(ctx, tx, f.ID, from.ID, v.ID)
	})
	if err == nil {
		_, err = s.adoptMovieCopy(ctx, titleID, v.ID, CopyAdoption{RelativePath: f.RelativePath, ConfirmedEdition: confirmed}, true, by)
	}
	if err != nil {
		// Put the note back and drop the empty Version: nothing half done.
		_ = s.Store.Write(ctx, func(tx *sql.Tx) error {
			return mediafiles.PutFoundNoteBackTx(ctx, tx, f, v.ID)
		})
		unlock()
		_ = RemoveVersion(ctx, s.Store, titleID, v.ID, by)
		return mediafiles.Version{}, fmt.Errorf("%w: %v", ErrNotACut, err)
	}
	s.linkLastCut(ctx, titleID, from, by)
	unlock()
	s.VersionEvent(ctx, t, "Added the "+v.Label+" Version from "+path.Base(f.RelativePath), v, by)
	return v, nil
}

// linkLastCut links the one cut left on Version from when it has no copy.
func (s *Service) linkLastCut(ctx context.Context, titleID int64, from mediafiles.Version, by domain.Actor) {
	if mediafiles.VersionHasLinkedFile(ctx, s.Store.Read(), from.ID) {
		return
	}
	notes, err := mediafiles.MoreThanOneNotes(ctx, s.Store.Read(), from.ID)
	if err != nil || len(notes) != 1 {
		return
	}
	_, _ = s.adoptMovieCopy(ctx, titleID, from.ID, CopyAdoption{RelativePath: notes[0].RelativePath}, true, by)
}

// CutName is the Version name a cut's file name gives: the text of its
// edition tag, else the part after the last " - ", as Jellyfin names versions
// ("Movie (1994) - Extended Cut"), else the edition the name gives, else
// "Other cut".
func CutName(name string) string {
	bare, tags := releasename.CutEditionTags(name)
	if len(tags) == 1 {
		if l, err := CleanLabel(tags[0]); err == nil {
			return l
		}
	}
	if i := strings.LastIndex(bare, " - "); i > 0 && len(tags) == 0 {
		if l, err := CleanLabel(strings.TrimSpace(bare[i+3:])); err == nil {
			return l
		}
	}
	return cmp.Or(importer.ParsedEdition(bare), "Other cut")
}
