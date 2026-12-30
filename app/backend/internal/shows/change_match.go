package shows

import (
	"cmp"
	"context"
	"database/sql"
	"log"
	"path"
	"slices"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// ChangeMatch makes a show title another show. A file goes to the episode
// of the new show with the season and episode number it had; one the new
// show does not list stays with the title as a leftover file. Files named
// only by air date or running number are placed again by the new show's own.
func (s *Service) ChangeMatch(ctx context.Context, titleID int64, id string, by domain.Actor) error {
	db := s.Store.Read()
	var cur mediafiles.Title
	if err := database.Get(ctx, db, "titles", titleID, &cur); err != nil {
		return err
	}
	if cur.Kind != "show" {
		return library.ErrNotShow
	}
	defs, err := library.ReadShowDefaults(ctx, db)
	if err != nil {
		return err
	}
	source := cur.MetadataSource
	sh, err := s.LookupShow(ctx, id, source)
	if err != nil {
		return err
	}
	if sh.Source != "" && metadata.ValidShowSource(sh.Source) {
		// The title's source has no link for this id: the show stays with
		// the source that knows it, as when a show is added.
		source = sh.Source
	}
	s.addAirTimes(ctx, &sh)
	refused := copiedTMDB(sh.IDs)
	s.fixCopiedTMDB(ctx, &sh)
	s.fillFromTMDB(ctx, &sh, refused)
	anime := s.AnimeAliases(ctx, "show", sh.IDs["tmdb"], sh.Name)
	unlock, err := s.Store.LockFilesCtx(ctx)
	if err != nil {
		return err
	}
	now := s.Clock()
	var was, t mediafiles.Title
	var sync ShowSync
	var freed []mediafiles.File
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if on, err := library.ShowOnNeverAdd(ctx, tx, sh.IDs); err != nil {
			return err
		} else if on {
			return ErrShowNeverAdd
		}
		var dup int64
		var err error
		if was, t, dup, err = s.StartMatchTx(ctx, tx, titleID, sh.IDs, by); err != nil {
			return err
		} else if dup != 0 {
			return &ShowAlreadyAddedError{TitleID: dup}
		}
		renumbered, err := renumberedFiles(ctx, tx, titleID)
		if err != nil {
			return err
		}
		// A file gone from disk stays: with no file to place, its episode
		// would be looked for again.
		if freed, err = mediafiles.FreeFilesTx(ctx, tx, titleID, func(f mediafiles.File) bool {
			return f.State == "present" && (noSeasonInName(f) || renumbered[f.ID])
		}, now, by); err != nil {
			return err
		}
		t.Aliases = append(t.Aliases, anime...)
		applyShow(&t, sh)
		t.MetadataSource, t.RefreshedAt = source, &now
		if err := database.Update(tx, "titles", &t, by); err != nil {
			return err
		}
		if t.Original() != was.Original() {
			if err := mediafiles.RepickMainAudioTx(ctx, tx, t, now, by); err != nil {
				return err
			}
		}
		// Seasons and episodes the old show did not have follow the choice
		// the title was added with. Future seasons only, or no new seasons,
		// is what a refresh goes by, which leaves the seasons here as they are.
		choice := ""
		if t.SeasonChoice != nil && *t.SeasonChoice != library.SeasonsFuture && t.NewPartsPolicy == "all" {
			choice = *t.SeasonChoice
		}
		if sync, err = syncShowTx(ctx, tx, t, sh, defs, choice, now, by); err != nil {
			return err
		}
		return library.RecheckGoodEnoughTx(ctx, tx, titleID, by)
	})
	unlock()
	if err != nil {
		return err
	}
	// Saved: what follows happens even when the person closes the page.
	ctx = context.WithoutCancel(ctx)
	if err := s.placeFreed(ctx, titleID, freed, by); err != nil {
		log.Printf("shows: place files of title %d: %v", titleID, err)
	}
	s.CachePoster(ctx, titleID, sh.Poster, by)
	s.MatchChanged(ctx, was, t, by)
	s.episodeGateEvents(ctx, t, sync.Opened, sync.Closed, by, nil)
	// The rescan places the files the old show had no episode for. It has
	// its own key: one already running may be reading the old show.
	if s.Queue != nil {
		if _, _, err := s.Queue.Enqueue(ctx, library.KindRescanTitle, &domain.Subject{Type: "title", ID: titleID}, nil,
			library.KindRescanTitle+":"+strconv.FormatInt(titleID, 10)+":match", by); err != nil {
			log.Printf("shows: queue rescan of title %d: %v", titleID, err)
		}
	}
	return nil
}

// placeFreed gives each file let go the episodes its name means in the new
// show; one that fits none waits as a leftover file.
func (s *Service) placeFreed(ctx context.Context, titleID int64, freed []mediafiles.File, by domain.Actor) error {
	if len(freed) == 0 {
		return nil
	}
	var t mediafiles.Title
	if err := database.Get(ctx, s.Store.Read(), "titles", titleID, &t); err != nil {
		return err
	}
	sh, byKey, order, err := storedShow(ctx, s.Store.Read(), t)
	if err != nil {
		return err
	}
	// Each Version has its own copy of an episode.
	vids, ids := map[int64][]library.AdoptVideo{}, map[string]int64{}
	for _, f := range freed {
		vids[f.VersionID] = append(vids[f.VersionID], library.AdoptVideo{Path: f.RelativePath, Size: f.Size})
		ids[strconv.FormatInt(f.VersionID, 10)+":"+f.RelativePath] = f.ID
	}
	var items []library.LeftoverMatch
	for version, vs := range vids {
		slices.SortStableFunc(vs, func(a, b library.AdoptVideo) int { return cmp.Compare(b.Size, a.Size) }) // biggest first
		for _, af := range mapEpisodeFiles(vs, sh, order) {
			m := library.LeftoverMatch{FileID: ids[strconv.FormatInt(version, 10)+":"+af.Path]}
			for _, k := range af.Keys {
				m.EpisodeIDs = append(m.EpisodeIDs, byKey[k])
			}
			if len(m.EpisodeIDs) > 0 {
				items = append(items, m)
			}
		}
	}
	return s.PlaceFreed(ctx, titleID, items, by)
}

// renumberedFiles are the Files the old show placed by its release numbers
// (another season and episode than its own), which the new show does not have.
func renumberedFiles(ctx context.Context, tx *sql.Tx, titleID int64) (map[int64]bool, error) {
	items, err := mediafiles.TitleEpisodes(ctx, tx, titleID)
	if err != nil {
		return nil, err
	}
	alt := map[int64]mediafiles.Numbers{}
	for _, it := range items {
		n := it.Numbers
		if n.Season != nil && n.Episode != nil && n.AltSeason != nil && n.AltEpisode != nil && (*n.AltSeason != *n.Season || *n.AltEpisode != *n.Episode) {
			alt[it.ID] = n
		}
	}
	out := map[int64]bool{}
	if len(alt) == 0 {
		return out, nil
	}
	held, err := mediafiles.HeldEpisodes(ctx, tx, titleID)
	if err != nil {
		return nil, err
	}
	for fileID, itemIDs := range held {
		n, ok := alt[itemIDs[0]]
		if !ok {
			continue
		}
		var f mediafiles.File
		if err := database.Get(ctx, tx, "files", fileID, &f); err != nil {
			return nil, err
		}
		if sh := parsedName(f).Show; sh != nil && len(sh.Seasons) == 1 && sh.Seasons[0] == *n.AltSeason && slices.Contains(sh.Episodes, *n.AltEpisode) {
			out[f.ID] = true
		}
	}
	return out, nil
}

func parsedName(f mediafiles.File) releasename.Result {
	base := path.Base(f.RelativePath)
	return releasename.Parse(base[:len(base)-len(path.Ext(base))], releasename.Hints{Size: f.Size, Show: true})
}

// noSeasonInName says a file's name gives only an air date or a running
// number: the old show gave its season and episode, so they mean nothing
// for the new one.
func noSeasonInName(f mediafiles.File) bool {
	p := parsedName(f)
	return p.Show != nil && len(p.Show.Seasons) == 0 && (p.Show.AirDate != "" || len(p.Show.Absolute) > 0)
}
