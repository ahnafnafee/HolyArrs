package library

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// planStopVersion works out stopping one Version. Nothing changes. Only its
// own files are planned; no other Version's file is ever listed.
func planStopVersion(ctx context.Context, db Reader, titleID, versionID int64, c RemoveChoice, now time.Time) (RemovePlan, mediafiles.Title, mediafiles.Version, error) {
	var t mediafiles.Title
	var v mediafiles.Version
	if err := database.Get(ctx, db, "titles", titleID, &t); err != nil {
		return RemovePlan{}, t, v, err
	}
	if t.State == "removed" {
		return RemovePlan{}, t, v, ErrAlreadyRemoved
	}
	if t.Kind != "movie" && t.Kind != "show" {
		return RemovePlan{}, t, v, ErrNotShow
	}
	v, err := versionOf(ctx, db, t.ID, versionID)
	if err != nil {
		return RemovePlan{}, t, v, err
	}
	rules, err := importer.ReadFileRules(ctx, db)
	if err != nil {
		return RemovePlan{}, t, v, err
	}
	p := RemovePlan{TitleID: t.ID, Name: t.Name, Scope: "version", Choice: c, Held: []RemoveFile{}, Kept: []RemoveFile{}, HoldingDays: rules.HoldingDays, DeleteAtOnce: rules.DeleteAtOnce}
	if !c.DeleteFiles {
		return p, t, v, nil
	}
	files, err := database.Select[mediafiles.File](ctx, db, "files", "state IN ('present', 'missing') AND version_id = ? ORDER BY id", v.ID)
	if err != nil {
		return p, t, v, err
	}
	for _, f := range files {
		if err := planFile(ctx, db, &p, t, f, c, rules.HoldingDays, now); err != nil {
			return p, t, v, err
		}
	}
	keepUsedSubtitles(&p)
	if p.Skipped {
		for _, h := range p.Held {
			h.To = ""
			h.Why, h.Reason = ErrProtectedCopy.Error(), "protected"
			p.Kept = append(p.Kept, h)
		}
		p.Held = []RemoveFile{}
	}
	return p, t, v, nil
}

// StopVersion stops one copy of a movie or show (apply false: only the
// plan): the Version and its episodes are no longer kept up to date, and with
// delete_files its imported and adopted files go to the holding folder. The
// Version stays, so Recently deleted can put the files back into it.
func (s *Service) StopVersion(ctx context.Context, titleID, versionID int64, c RemoveChoice, apply bool, by domain.Actor) (RemovePlan, error) {
	c = handsOffChoice(ctx, s.Store.Read(), c)
	unlock := s.Store.LockFiles()
	defer unlock()
	p, t, v, err := planStopVersion(ctx, s.Store.Read(), titleID, versionID, c, s.now())
	if err != nil || !apply {
		return p, err
	}
	if p.Skipped {
		return p, ErrProtectedCopy
	}
	if c.DeleteFiles {
		if err := versionIdle(ctx, s.Store.Read(), v.ID); err != nil {
			return p, err
		}
	}
	// Turned off first, so a delete that fails half-way cannot fetch again
	// what it already removed.
	if err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := dropKeptEpisodes(ctx, tx, v.ID, by); err != nil {
			return err
		}
		v.KeepUpToDate = false
		return database.Update(tx, "versions", &v, by)
	}); err != nil {
		return p, err
	}
	// The episodes the files held, read before their Slots are emptied.
	var items []int64
	var labels []string
	if t.Kind == "show" {
		for _, h := range p.Held {
			ids, names := s.episodesOfFile(ctx, h.FileID)
			items, labels = append(items, ids...), append(labels, names...)
		}
		slices.Sort(labels)
	}
	holdErr := s.holdFiles(ctx, &p, t.ID, by)
	ctx = context.WithoutCancel(ctx) // files may have gone by now
	partWay := s.partWayEvent(ctx, t, p, by)
	// holdFiles leaves only what really moved in Held.
	if err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		for _, h := range p.Held {
			if err := mediafiles.EmptySlotsOfFileTx(ctx, tx, h.FileID, "its file was deleted", s.now(), by); err != nil {
				return err
			}
		}
		_, err := goodEnoughTx(ctx, tx, v, t.KeepUpToDate, by)
		return err
	}); err != nil {
		return p, err
	}
	if holdErr != nil {
		if len(p.Held) > 0 {
			s.Emit(ctx, partWay)
			s.Publish("title", map[string]any{"id": t.ID})
		}
		return p, holdErr
	}
	p.Applied = true
	s.VersionEvent(ctx, t, "Stopped the "+v.Label+" Version", v, by)
	if len(p.Held) > 0 {
		s.removeEmptyFolders(ctx, t.ID, p.Held, false)
		removeLeftoverDirs(p.Held)
		e := &domain.Event{Actor: by, Kind: domain.EventMovieFileRemoved, TitleID: &t.ID, Summary: "Deleted the " + v.Label + " files of " + t.Name,
			Data:     map[string]any{"version_id": v.ID, "path": p.Held[0].Path, "held_path": p.Held[0].To, "delete_files": true, "held": len(p.Held), "kept": len(p.Kept)},
			GroupKey: GroupKey(t.ID)}
		if t.Kind == "show" {
			e.Kind = domain.EventEpisodesRemoved
			e.Data["episodes"], e.Data["item_ids"] = labels, items
		}
		s.Emit(ctx, e)
	}
	s.Publish("title", map[string]any{"id": t.ID})
	return p, nil
}
