package library

import (
	"context"
	"database/sql"
	"os"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// lookAgainDeleted makes what a main File gone from disk filled wanted
// again, when the owner chose that for its kind (the old apps' behaviour
// with their "unmonitor deleted" switch off). Only a rescan calls it, after
// the mass-gone guard, so a dropped mount never starts downloads; a file
// deleted through HolyArrs already empties its Slots.
func (s *Service) lookAgainDeleted(ctx context.Context, lf mediafiles.LibraryFolder, f mediafiles.File, by domain.Actor) error {
	if f.Role != "main" || lf.Kind != "movie" && lf.Kind != "show" && lf.Kind != "music" {
		return nil
	}
	rules, err := importer.ReadFileRules(ctx, s.Store.Read())
	if err != nil {
		return err
	}
	if !lookAgainFor(rules, lf.Kind) {
		return nil
	}
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := mediafiles.LookAgainMissingTx(ctx, tx, f.ID, s.now(), by)
		return err
	})
}

// lookAgainMissing makes what a File marked missing earlier filled wanted
// again, because the owner asked for it in the disk check. A File that
// changed since, or is on disk after all, is left alone. It reports whether
// it did.
func (s *Service) lookAgainMissing(ctx context.Context, lf mediafiles.LibraryFolder, f mediafiles.File, dirs map[string][]os.DirEntry, by domain.Actor) (bool, error) {
	if f.State != "missing" || f.Role != "main" {
		return false, nil
	}
	cur, ok, err := s.unchangedFile(ctx, f, lf.ID)
	if err != nil || !ok || lookOnDisk(lf.Path, cur.RelativePath, dirs) != diskGone {
		return false, err
	}
	freed := false
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		freed, err = mediafiles.LookAgainMissingTx(ctx, tx, cur.ID, s.now(), by)
		return err
	})
	return freed, err
}

// lookAgainFor and unkeepFor read the owner's deleted-file choice for a
// Library folder kind.
func lookAgainFor(r importer.FileRules, kind string) bool {
	switch kind {
	case "movie":
		return r.LookAgainDeletedMovies
	case "show":
		return r.LookAgainDeletedEpisodes
	case "music":
		return r.LookAgainDeletedTracks
	}
	return false
}

func unkeepFor(r importer.FileRules, kind string) bool {
	switch kind {
	case "movie":
		return r.UnkeepDeletedMovies
	case "show":
		return r.UnkeepDeletedEpisodes
	case "music":
		return r.UnkeepDeletedTracks
	}
	return false
}
