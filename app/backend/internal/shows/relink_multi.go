package shows

import (
	"context"
	"database/sql"
	"log"
	"path"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const (
	multiRelinkedSetting    = "multi_episode_files_relinked"
	importedRelinkedSetting = "imported_multi_episode_files_relinked"
)

// RelinkMultiEpisode runs once per install for each way a file came in. Before
// 1.3.0 a file named "1x09-10" was adopted as its first episode alone, and
// before 1.4.17 a double picked for one episode was imported for that one
// alone. A rescan never reads a linked file again, so the others stayed
// missing. Each file whose name gives more episodes than it fills, the filled
// ones among them, takes the others while they are empty. It returns how many
// files changed.
func (s *Service) RelinkMultiEpisode(ctx context.Context) (int, error) {
	adopted, err := s.relinkOrigin(ctx, "adopted", multiRelinkedSetting)
	if err != nil {
		return adopted, err
	}
	imported, err := s.relinkOrigin(ctx, "imported", importedRelinkedSetting)
	return adopted + imported, err
}

func (s *Service) relinkOrigin(ctx context.Context, origin, setting string) (int, error) {
	db := s.Store.Read()
	if database.SettingOr(ctx, db, "this_app", setting, "") != "" {
		return 0, nil
	}
	versions, err := mediafiles.ShowVersions(ctx, db)
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, v := range versions {
		n, err := s.relinkVersion(ctx, v, origin)
		changed += n
		if err != nil {
			return changed, err
		}
	}
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		return database.PutSetting(tx, "this_app", setting, time.Now().UTC().Format(time.RFC3339), domain.System, time.Now())
	})
	if changed > 0 {
		log.Printf("library: %d multi-episode files now fill all their episodes", changed)
	}
	return changed, err
}

func (s *Service) relinkVersion(ctx context.Context, v mediafiles.Version, origin string) (int, error) {
	db := s.Store.Read()
	files, err := database.Select[mediafiles.File](ctx, db, "files",
		"version_id = ? AND origin = ? AND role = 'main' AND state = 'present'", v.ID, origin)
	if err != nil || len(files) == 0 || mediafiles.SeasonsDiffer(ctx, db, v.TitleID) == 1 {
		return 0, err
	}
	var t mediafiles.Title
	if err := database.Get(ctx, db, "titles", v.TitleID, &t); err != nil {
		return 0, err
	}
	sh, byKey, order, err := storedShow(ctx, db, t)
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, f := range files {
		// The name on disk, then the release name: a file renamed since
		// keeps its old name there.
		names := []string{f.RelativePath}
		if origin == "imported" {
			// The import wrote the name on disk from what the file itself
			// says, which can be less than its release; it also takes a number
			// of an episode's name for a range, which the release name tells.
			if f.ReleaseName == nil || !importer.ListsEpisodes(*f.ReleaseName, releasename.Parse(*f.ReleaseName, releasename.Hints{Size: f.Size, Show: true})) {
				continue
			}
		} else if f.ReleaseName != nil {
			names = append(names, *f.ReleaseName+path.Ext(f.RelativePath))
		}
		for _, name := range names {
			// Only a name with more numbers than the file fills is matched:
			// matching every file of a long show would be slow.
			p := releasename.Parse(path.Base(name), releasename.Hints{Size: f.Size, Show: true})
			if p.Show == nil || len(p.Show.Episodes) <= len(f.SlotIDs) {
				continue
			}
			af := mapEpisodeFiles([]library.AdoptVideo{{Path: name, Size: f.Size}}, sh, order)[0]
			if len(af.Keys) <= len(f.SlotIDs) {
				continue
			}
			var slotIDs []int64
			for _, k := range af.Keys {
				if sid, err := mediafiles.SlotIDOfItem(ctx, db, byKey[k], v.ID); err == nil {
					slotIDs = append(slotIDs, sid)
				}
			}
			ok, err := s.fillMore(ctx, f, slotIDs, len(af.Keys))
			if err != nil {
				return changed, err
			}
			if ok {
				changed++
				break
			}
		}
	}
	return changed, nil
}

// fillMore puts f on the empty Slots among slotIDs, which must be all keys
// of its name and hold every Slot f already fills.
func (s *Service) fillMore(ctx context.Context, f mediafiles.File, slotIDs []int64, keys int) (bool, error) {
	if len(f.SlotIDs) == 0 || len(slotIDs) != keys ||
		slices.ContainsFunc(f.SlotIDs, func(id int64) bool { return !slices.Contains(slotIDs, id) }) {
		return false, nil
	}
	done := false
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		var have mediafiles.Slot
		if err := database.Get(ctx, tx, "slots", f.SlotIDs[0], &have); err != nil {
			return err
		}
		if have.FileID == nil || *have.FileID != f.ID {
			return nil
		}
		var empty []int64
		for _, sid := range slotIDs {
			if slices.Contains(f.SlotIDs, sid) {
				continue
			}
			var sl mediafiles.Slot
			if err := database.Get(ctx, tx, "slots", sid, &sl); err != nil {
				return err
			}
			switch sl.State {
			case mediafiles.SlotRemoved, mediafiles.SlotChosen, mediafiles.SlotDownloading, mediafiles.SlotImporting:
				return nil
			}
			if sl.FileID != nil {
				return nil
			}
			if sl.ActiveDownloadID != nil {
				if running, err := downloads.RunningTx(tx, *sl.ActiveDownloadID); err != nil || running {
					return err
				}
			}
			empty = append(empty, sid)
		}
		for _, sid := range empty {
			if err := mediafiles.ShareFileTx(tx, sid, have); err != nil {
				return err
			}
		}
		// Read again here: another start-up chore may have written the row.
		var now mediafiles.File
		if err := database.Get(ctx, tx, "files", f.ID, &now); err != nil {
			return err
		}
		now.SlotIDs = slotIDs
		done = true
		return database.Update(tx, "files", &now, domain.System)
	})
	return done && err == nil, err
}
