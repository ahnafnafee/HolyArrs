package library

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// letGoFiles takes the files off the tracks a new Pressing no longer has.
type letGoFiles func(ctx context.Context, titleID int64, trackIDs []int64, by domain.Actor) error

// holdDroppedFiles is what a person's choice of Pressing does: the files of
// those tracks are deleted as the file rules say.
func (s *Service) holdDroppedFiles(ctx context.Context, titleID int64, trackIDs []int64, by domain.Actor) error {
	_, err := s.RemoveEpisodes(ctx, titleID, RemoveScope{TrackIDs: trackIDs}, RemoveChoice{DeleteFiles: true}, true, by)
	return err
}

// ChooseEditionKeepingFiles is ChooseEdition for an approved request: nobody
// chose to remove anything, so the files of tracks that edition lacks stay
// where they are, as after a refresh.
func (s *Service) ChooseEditionKeepingFiles(ctx context.Context, partID int64, release string, by domain.Actor) (bool, error) {
	return s.chooseEdition(ctx, partID, release, by, func(context.Context, int64, []int64, domain.Actor) error { return nil })
}

// unlinkDroppedFiles is what an import does: it never deletes or moves a
// file. The folder scan that runs beside it may have linked a file to a track
// of the usual Pressing already; that file stays where it is, fills no track
// and is listed with the Version's unmatched files.
func (s *Service) unlinkDroppedFiles(versionID int64) letGoFiles {
	return func(ctx context.Context, _ int64, trackIDs []int64, by domain.Actor) error {
		return s.Store.Write(ctx, func(tx *sql.Tx) error {
			files, err := mediafiles.AdoptedFilesOnItems(ctx, tx, versionID, trackIDs)
			if err != nil {
				return err
			}
			for _, id := range files {
				if err := mediafiles.UnlinkFileTx(ctx, tx, id, importer.FoundNoTrack, s.now(), by); err != nil {
					return err
				}
			}
			return nil
		})
	}
}

// dropLeftTracks deals with the tracks of an album that its new Pressing
// lacks and a file or download still holds: letGo takes the files off, then
// the tracks nothing holds any more go. A track in byNumber was left out by
// the titles alone: its file stays where it is, as after a refresh.
func (s *Service) dropLeftTracks(ctx context.Context, titleID int64, p mediafiles.Part, tracks []domain.PressingTrack, byNumber map[int64]bool,
	letGo letGoFiles, by domain.Actor) error {
	dropped, err := database.Select[mediafiles.Item](ctx, s.Store.Read(), "items", "part_id = ? AND kind = 'track' AND dropped_at IS NOT NULL", p.ID)
	if err != nil {
		return err
	}
	ids := make([]int64, 0, len(dropped))
	for _, it := range dropped {
		if !byNumber[it.ID] {
			ids = append(ids, it.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if err := letGo(ctx, titleID, ids, by); err != nil {
		return err
	}
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := syncTracksTx(ctx, tx, titleID, p, tracks, s.now(), by)
		return err
	})
}
