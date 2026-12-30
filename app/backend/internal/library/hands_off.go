package library

import (
	"context"
	"errors"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// folderErrs are the refusals of one kind of Library folder.
var folderErrs = map[string][2]error{
	"movie": {ErrNoFolder, ErrNotMovieFolder},
	"show":  {ErrNoShowFolder, ErrNotShowFolder},
	"music": {ErrNoMusicFolder, ErrNotMusicFolder},
}

// TitleFolder picks the Library folder a new title of kind (movie, show or
// music) goes into: id when given (a pick by hand always wins), else the
// folder set on the Pick rules the add asked for, else the storage groups' pick (see PlaceNewTitle), else the first real folder of
// the kind when no storage group holds one. rules is the Pick rules the add
// asked for (0: none), downloadPaths the Downloader folders, unattended an
// add nobody can be asked about; they only count for the storage groups. In hands-off mode a title with no folder of its
// kind goes under the stand-in folder, and hands is true: the folder is never
// checked on disk, since nothing is written there. Hands-off mode places
// nothing, so it leaves the storage groups out too. turn is the round robin
// pick the add holds: KeepTurn once the title is made, DropTurn otherwise.
func TitleFolder(ctx context.Context, s *database.Store, id int64, kind string, rules int64, downloadPaths []string, unattended bool, by domain.Actor) (lf mediafiles.LibraryFolder, hands bool, turn *Turn, err error) {
	db := s.Read()
	hands = parts.HandsOff(ctx, db)
	errs := folderErrs[kind]
	if id == 0 && !hands {
		id = RulesFolder(ctx, db, rules, kind)
	}
	if id == 0 && !hands {
		p, err := PlaceNewTitle(ctx, s, PlaceRequest{Kind: kind, PickRulesID: rules, DownloadPaths: downloadPaths, Unattended: unattended}, false)
		if err != nil || p.Used {
			return p.Folder, false, p.Turn, err
		}
	}
	if id == 0 {
		lf, found, err := mediafiles.FirstRealFolder(ctx, db, kind)
		if err != nil {
			return lf, hands, nil, err
		}
		if found {
			return lf, hands, nil, nil
		}
		if !hands {
			return lf, false, nil, errs[0]
		}
		lf, err = mediafiles.StandInFolder(ctx, s, kind, by)
		return lf, true, nil, err
	}
	if err := database.Get(ctx, db, "library_folders", id, &lf); errors.Is(err, database.ErrNotFound) {
		return lf, hands, nil, errs[0]
	} else if err != nil {
		return lf, hands, nil, err
	}
	if lf.Kind != kind {
		return lf, hands, nil, errs[1]
	}
	return lf, hands || lf.StandIn, nil, nil
}

// handsOffChoice keeps every file in hands-off mode: removing a title then
// only takes it out of HolyArrs, whatever was asked.
func handsOffChoice(ctx context.Context, db database.Querier, c RemoveChoice) RemoveChoice {
	if c.DeleteFiles && parts.HandsOff(ctx, db) {
		c.DeleteFiles = false
	}
	return c
}

// scanHandsOff is scan_title in hands-off mode: no folder is looked at, and
// the chain goes on, since the search after the scan was asked for and needs
// no file. An artist's scan also takes in the files on disk, so that part is
// left to a rescan, which waits until the mode is turned off.
func (s *Service) scanHandsOff(ctx context.Context, r *jobs.Run, titleID int64, kind string) error {
	if kind == "artist" {
		if _, _, err := s.Queue.Enqueue(ctx, KindRescanTitle, &domain.Subject{Type: "title", ID: titleID}, nil,
			KindRescanTitle+":"+strconv.FormatInt(titleID, 10), JobActor(r)); err != nil {
			return err
		}
	}
	return s.RunNextStep(ctx, r, titleID)
}
