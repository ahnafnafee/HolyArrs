package library

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// MainHandover is the Version that becomes main when a person removes the
// main one, or 0 when main stays: it holds a file, an old copy of it could
// not be put back, or the title has no other Version. The oldest Version
// holding a file takes over, else the oldest. The title page asks this too,
// so its menu and question match what removing does.
func MainHandover(ctx context.Context, q database.Lister, titleID int64) (int64, error) {
	holds, err := versionHolds(ctx, q, titleID)
	if err != nil {
		return 0, err
	}
	return handover(holds), nil
}

func versionHolds(ctx context.Context, q database.Lister, titleID int64) ([]mediafiles.VersionHold, error) {
	return mediafiles.VersionHolds(ctx, q, titleID, importer.HoldingDir+"/")
}

func handover(holds []mediafiles.VersionHold) int64 {
	var next int64
	filled := false
	for _, h := range holds {
		switch {
		case h.Main && (h.Stuck || holdsFiles(h)):
			return 0
		case h.Main:
		case next == 0 || h.Filled && !filled:
			next, filled = h.ID, h.Filled
		}
	}
	return next
}

// holdsFiles says a Version has a file on disk that its removal would lose
// sight of: one that fills it, or a noted video that is not an extra.
func holdsFiles(h mediafiles.VersionHold) bool { return h.Filled || unmatched(h) }

// unmatched says a scan noted a video on the Version that is not an extra. One
// a person dismissed counts too: a scan would take it for a new one once its
// note is gone.
func unmatched(h mediafiles.VersionHold) bool {
	return slices.ContainsFunc(h.Notes, func(n mediafiles.VersionNote) bool { return !extraNote(h.Folder, n) })
}

// extraNote is true for a noted extra, such as a trailer. A show scan gives an extra the
// reason of any video without episode numbers, and a show's Specials folder
// holds episodes.
func extraNote(folder string, n mediafiles.VersionNote) bool {
	if n.Reason == "extra" {
		return true
	}
	if n.Reason != "" && n.Reason != "no_episode_numbers" {
		return false
	}
	rel := strings.TrimPrefix(n.Path, folder+"/")
	if slices.ContainsFunc(strings.Split(rel, "/"), func(dir string) bool { return folderWords(dir) == "specials" }) {
		return false
	}
	return movieExtraIn(folder, rel)
}

// unshareLast takes the shared mark off the one Version of a movie left in the
// folder that gone, a removed Version of it, was in, so scans look in the
// folder again. It stays while the folder also holds other movies, or videos
// nobody matched: those are not this movie's to take.
func unshareLast(ctx context.Context, tx *sql.Tx, gone mediafiles.Version) error {
	left, err := versionHolds(ctx, tx, gone.TitleID)
	if err != nil {
		return err
	}
	left = slices.DeleteFunc(left, func(h mediafiles.VersionHold) bool {
		return h.LibraryFolderID != gone.LibraryFolderID || !strings.EqualFold(h.Folder, gone.FolderName)
	})
	if len(left) != 1 || unmatched(left[0]) {
		return nil
	}
	if n, err := mediafiles.OthersFilesIn(ctx, tx, gone); err != nil || n > 0 {
		return err
	}
	return mediafiles.ShareIfOthers(tx, left[0].ID)
}
