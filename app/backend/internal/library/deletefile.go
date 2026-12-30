package library

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// Refusals of a single file delete.
var (
	ErrNotMovieFile  = errors.New("only a movie's file can be deleted on its own; for a show or an artist choose episodes or tracks")
	ErrNoSuchFile    = errors.New("the file chosen is not one of this movie's")
	ErrProtectedFile = errors.New("this copy is protected; remove its protection first")
)

// ErrFileKept is returned when the chosen file may not be deleted; its
// message is the reason the plan gives.
type ErrFileKept struct{ Why string }

func (e ErrFileKept) Error() string { return "the file can't be deleted: " + e.Why }

// planRemoveFile works out deleting one file of a movie, or of a show
// (kind). Nothing changes.
func planRemoveFile(ctx context.Context, db Reader, titleID, fileID int64, kind string, c RemoveChoice, now time.Time) (RemovePlan, mediafiles.Title, mediafiles.File, error) {
	var t mediafiles.Title
	var f mediafiles.File
	if err := database.Get(ctx, db, "titles", titleID, &t); err != nil {
		return RemovePlan{}, t, f, err
	}
	if t.State == "removed" {
		return RemovePlan{}, t, f, ErrAlreadyRemoved
	}
	if t.Kind != kind && kind == "show" {
		return RemovePlan{}, t, f, ErrNotShow
	}
	if t.Kind != kind {
		return RemovePlan{}, t, f, ErrNotMovieFile
	}
	f, ok, err := mediafiles.TitleFile(ctx, db, t.ID, fileID)
	if err != nil {
		return RemovePlan{}, t, f, err
	}
	if !ok {
		return RemovePlan{}, t, f, ErrNoSuchFile
	}
	// A protected copy is never deleted from its row, acknowledged or not:
	// the owner removes its protection first.
	if f.Protected {
		return RemovePlan{}, t, f, ErrProtectedFile
	}
	rules, err := importer.ReadFileRules(ctx, db)
	if err != nil {
		return RemovePlan{}, t, f, err
	}
	p := RemovePlan{TitleID: t.ID, Name: t.Name, Scope: "file", Choice: c, Held: []RemoveFile{}, Kept: []RemoveFile{}, HoldingDays: rules.HoldingDays, DeleteAtOnce: rules.DeleteAtOnce}
	if err := planFile(ctx, db, &p, t, f, c, rules.HoldingDays, now); err != nil {
		return p, t, f, err
	}
	keepUsedSubtitles(&p)
	if p.Skipped {
		for _, h := range p.Held {
			h.To = ""
			h.Why = ErrProtectedFile.Error()
			p.Kept = append(p.Kept, h)
		}
		p.Held = []RemoveFile{}
	}
	return p, t, f, nil
}

// RemoveFileOf deletes one file of a movie (apply false: only the plan). An
// imported or adopted file outside a look-only Library folder goes to the
// holding folder with the subtitles beside it, where Recently deleted can
// restore it. The movie stays: the Slots the file filled want a copy again,
// and Keep up to date goes off for it when the owner chose that for files
// deleted from disk.
func (s *Service) RemoveFileOf(ctx context.Context, titleID, fileID int64, c RemoveChoice, apply bool, by domain.Actor) (RemovePlan, error) {
	return s.removeOneFile(ctx, "movie", titleID, fileID, c, apply, by)
}

// RemoveLeftover deletes one leftover copy of a title: a found video with
// a leftover reason the person has not left alone. It goes to the holding
// folder like any deleted file (or for good with delete-at-once), and
// Recently deleted can restore it. Its title's Slots and Keep up to date
// are never touched. Look-only and hands-off folders and protected files
// keep it, as for any file.
func (s *Service) RemoveLeftover(ctx context.Context, titleID, fileID int64, by domain.Actor) (RemovePlan, error) {
	var t mediafiles.Title
	if err := database.Get(ctx, s.Store.Read(), "titles", titleID, &t); err != nil {
		return RemovePlan{}, err
	}
	c := RemoveChoice{DeleteFiles: true, Leftover: true}
	f, ok, err := mediafiles.TitleFile(ctx, s.Store.Read(), t.ID, fileID)
	if err != nil {
		return RemovePlan{}, err
	}
	if !ok {
		return RemovePlan{}, ErrNoSuchFile
	}
	fills, err := mediafiles.FileFillsListed(ctx, s.Store.Read(), f.ID)
	if err != nil {
		return RemovePlan{}, err
	}
	if fills || !leftoverCopy(f, c) {
		return RemovePlan{}, ErrFileKept{Why: "it is not a leftover copy"}
	}
	return s.removeOneFile(ctx, t.Kind, titleID, fileID, c, true, by)
}

// leftoverCopy says c is a leftover delete and f is a found file kept
// with a leftover reason and not left alone.
func leftoverCopy(f mediafiles.File, c RemoveChoice) bool {
	return c.Leftover && f.Origin == "found" && f.LeftoverReason != nil && *f.LeftoverReason != "" && !f.LeftoverDismissed
}

// RemoveEpisodeFile deletes one file of a show, as the old apps' API does:
// only that file, never another Version's copy of the same episodes. Like
// a movie's file it goes to the holding folder, its episodes want a copy
// again, and Keep up to date goes off for them only when the owner chose
// that for files deleted from disk. The show stays.
func (s *Service) RemoveEpisodeFile(ctx context.Context, showID, fileID int64, by domain.Actor) (RemovePlan, error) {
	return s.removeOneFile(ctx, "show", showID, fileID, RemoveChoice{DeleteFiles: true, arrFile: true}, true, by)
}

// RemoveMovieFile handles a single file delete from the Radarr API.
func (s *Service) RemoveMovieFile(ctx context.Context, movieID, fileID int64, by domain.Actor) (RemovePlan, error) {
	return s.removeOneFile(ctx, "movie", movieID, fileID, RemoveChoice{DeleteFiles: true, arrFile: true}, true, by)
}

func (s *Service) removeOneFile(ctx context.Context, kind string, titleID, fileID int64, c RemoveChoice, apply bool, by domain.Actor) (RemovePlan, error) {
	c = handsOffChoice(ctx, s.Store.Read(), c)
	unlock := s.Store.LockFiles()
	defer unlock()
	p, t, f, err := planRemoveFile(ctx, s.Store.Read(), titleID, fileID, kind, c, s.now())
	if err != nil || !apply {
		return p, err
	}
	if p.Skipped {
		return p, ErrProtectedFile
	}
	if len(p.Held) == 0 && p.absent == nil {
		why := "it is kept"
		if len(p.Kept) > 0 {
			why = p.Kept[0].Why
		}
		return p, ErrFileKept{Why: why}
	}
	var removed RemoveFile
	if p.absent != nil {
		removed = *p.absent
	} else {
		if err := s.holdFiles(ctx, &p, t.ID, by); err != nil {
			return p, err
		}
		removed = p.Held[0]
	}
	ctx = context.WithoutCancel(ctx) // the file has gone by now
	// The episodes the file held, named for hooks, alerts and media
	// servers, read before its Slots are emptied.
	var items []int64
	var labels []string
	if kind == "show" {
		items, labels = s.episodesOfFile(ctx, f.ID)
	}
	// As when the file is deleted from disk: the owner's switch decides
	// whether the movie keeps looking for a copy.
	if c.Leftover {
		// A leftover fills no Slot: nothing wants a copy again.
		s.removeEmptyFolders(ctx, t.ID, p.Held, false)
		p.Applied = true
		s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventMovieFileRemoved, TitleID: &t.ID, Summary: "Deleted " + filepath.Base(f.RelativePath) + " of " + t.Name,
			Data: map[string]any{"file_id": f.ID, "path": f.RelativePath, "held_path": p.Held[0].To, "delete_files": true, "held": len(p.Held), "leftover": true}, GroupKey: GroupKey(t.ID)})
		s.Publish("title", map[string]any{"id": t.ID})
		return p, nil
	}
	var lf mediafiles.LibraryFolder
	if database.Get(ctx, s.Store.Read(), "library_folders", removed.LibraryFolderID, &lf) == nil {
		if err := s.unkeepDeleted(ctx, lf, f, by); err != nil {
			return p, err
		}
	}
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if p.absent != nil {
			// Free the original path for a replacement without inventing a held copy.
			gone := importer.GoneDir + "/" + f.RelativePath + "~" + strconv.FormatInt(f.ID, 10)
			if err := s.markRemovedTx(ctx, tx, f.ID, gone, by); err != nil {
				return err
			}
		}
		return mediafiles.EmptySlotsOfFileTx(ctx, tx, f.ID, "its file was deleted", s.now(), by)
	})
	if err != nil {
		return p, err
	}
	if p.absent == nil {
		s.removeEmptyFolders(ctx, t.ID, p.Held, false)
	}
	p.Applied = true
	data := map[string]any{"file_id": f.ID, "path": f.RelativePath, "held_path": removed.To, "delete_files": true, "held": len(p.Held)}
	ev := &domain.Event{Actor: by, Kind: domain.EventMovieFileRemoved, TitleID: &t.ID, Summary: "Deleted " + filepath.Base(f.RelativePath) + " of " + t.Name,
		Data: data, GroupKey: GroupKey(t.ID)}
	if kind == "show" {
		ev.Kind, ev.Summary = domain.EventEpisodesRemoved, "Deleted "+filepath.Base(f.RelativePath)+" of "+t.Name+" "+strings.Join(labels, ", ")
		data["episodes"], data["item_ids"], data["kept"] = labels, items, 0
	}
	s.Emit(ctx, ev)
	s.Publish("title", map[string]any{"id": t.ID})
	return p, nil
}

// episodesOfFile reads the episodes a show file holds and their labels
// (S01E02), in episode order.
func (s *Service) episodesOfFile(ctx context.Context, fileID int64) ([]int64, []string) {
	db := s.Store.Read()
	slots, items, err := mediafiles.SlotsOfFile(ctx, db, fileID)
	if err != nil {
		return nil, nil
	}
	labels := make([]string, 0, len(slots))
	for _, sid := range slots {
		labels = append(labels, EpisodeLabel(ctx, db, sid))
	}
	return items, labels
}
