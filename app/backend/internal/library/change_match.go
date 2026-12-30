package library

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"slices"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Errors from changing what a title is matched to.
var (
	ErrTitleBusy    = errors.New("this title has a search, download or import under way; wait for it to finish or stop it first")
	ErrSameMatch    = errors.New("the title is already matched to this one")
	ErrMatchChanged = errors.New("the match was changed while the details were being read; refresh again")
)

// ChangeMatch makes a Library title another movie, show or artist: its
// name, dates, pictures and episodes or albums become the new one's. The
// title keeps its row, so its files, copies, choices and History stay, and
// no file moves on disk. id is one of the new match's ids ("tmdb:603",
// "tvdb:78804", "mbid:<id>").
func (s *Service) ChangeMatch(ctx context.Context, titleID int64, id string, by domain.Actor) error {
	var t mediafiles.Title
	if err := database.Get(ctx, s.Store.Read(), "titles", titleID, &t); err != nil {
		return err
	}
	switch t.Kind {
	case "show":
		return s.showParts().ChangeMatch(ctx, titleID, id, by)
	case "artist":
		return s.changeArtistMatch(ctx, titleID, id, by)
	}
	return s.changeMovieMatch(ctx, titleID, id, by)
}

// StartMatchTx readies a title for another match: it refuses a title that is
// busy or already is that one, then clears what belonged to the old match.
// was is the title as it stood and t the title to fill in and save. dup is
// the other title that already has the new match, when there is one.
func (s *Service) StartMatchTx(ctx context.Context, tx *sql.Tx, titleID int64, ids map[string]string, by domain.Actor) (was, t mediafiles.Title, dup int64, err error) {
	if err = database.Get(ctx, tx, "titles", titleID, &was); err != nil {
		return
	}
	if was.State == "removed" {
		err = database.ErrNotFound
		return
	}
	if was.SameMatch(ids) {
		err = ErrSameMatch
		return
	}
	if dup, err = mediafiles.OtherTitleWithID(ctx, tx, was.Kind, titleID, ids); err != nil || dup != 0 {
		return
	}
	if busy, berr := s.titleAtWorkTx(ctx, tx, was); berr != nil {
		err = berr
		return
	} else if busy {
		err = ErrTitleBusy
		return
	}
	if s.ForgetMatch != nil {
		if err = s.ForgetMatch(ctx, tx, titleID); err != nil {
			return
		}
	}
	if err = mediafiles.ForgetMatchTx(ctx, tx, titleID, s.now(), by); err != nil {
		return
	}
	if err = s.unlinkDownloads(tx, titleID); err != nil {
		return
	}
	if err = database.Get(ctx, tx, "titles", titleID, &t); err != nil {
		return
	}
	t.ForgetMatch()
	return
}

// titleAtWorkTx says whether a search, download or import is under way for
// the title. A search started by hand on a Slot that waits leaves the Slot's
// state alone, so running search Jobs are looked at too.
func (s *Service) titleAtWorkTx(ctx context.Context, tx *sql.Tx, t mediafiles.Title) (bool, error) {
	// An artist's tracks are replaced, so a download waiting for a person
	// would lose the ones it is for; a movie or an episode keeps it.
	if busy, err := mediafiles.TitleAtWorkTx(ctx, tx, t.ID, t.Kind == "artist"); busy || err != nil {
		return busy, err
	}
	slots, err := mediafiles.TitleSlotIDs(ctx, tx, t.ID)
	if err != nil {
		return false, err
	}
	if s.SlotsDownloading != nil {
		if busy, err := s.SlotsDownloading(ctx, tx, slots); busy || err != nil {
			return busy, err
		}
	}
	parts, err := mediafiles.TitlePartIDs(ctx, tx, t.ID)
	if err != nil {
		return false, err
	}
	for _, k := range []struct {
		kind string
		ids  []int64
	}{{jobs.KindSearchSlot, slots}, {jobs.KindSearchSeason, parts}, {jobs.KindSearchAlbum, parts}} {
		if busy, err := jobs.RunningFor(ctx, tx, k.kind, k.ids); busy || err != nil {
			return busy, err
		}
	}
	// A feed check reads what every title looks for once, at its start.
	return jobs.KindRunning(ctx, tx, jobs.KindFeedCheck)
}

// MatchChanged tells History and the parts of the app that follow titles.
func (s *Service) MatchChanged(ctx context.Context, was, t mediafiles.Title, by domain.Actor) {
	mediafiles.DropSavedTrailer(ctx, s.Store, t.ID)
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventMatchChanged, TitleID: &t.ID, GroupKey: GroupKey(t.ID),
		Summary: "Changed the match from " + nameAndYear(was) + " to " + nameAndYear(t),
		Data:    map[string]any{"from": nameAndYear(was), "to": nameAndYear(t), "from_ids": was.SourceIDs, "to_ids": t.SourceIDs}})
}

// PlaceFreed links files a changed match let go to the episodes their names
// give in the new show, where they lie, keeping what is known of each.
func (s *Service) PlaceFreed(ctx context.Context, titleID int64, items []LeftoverMatch, by domain.Actor) error {
	if len(items) == 0 {
		return nil
	}
	_, err := s.matchLeftovers(ctx, titleID, items, false, by, false)
	return err
}

func nameAndYear(t mediafiles.Title) string {
	if t.Year == nil {
		return t.Name
	}
	return t.Name + " (" + strconv.Itoa(*t.Year) + ")"
}

// StillMatchedTx reads t again and refuses when its match changed since it
// was read: details of the old match must not be written over the new one.
func StillMatchedTx(ctx context.Context, tx *sql.Tx, t *mediafiles.Title) error {
	var cur mediafiles.Title
	if err := database.Get(ctx, tx, "titles", t.ID, &cur); err != nil {
		return err
	}
	if len(t.SourceIDs) > 0 && !cur.SameMatch(t.SourceIDs) {
		return ErrMatchChanged
	}
	*t = cur
	return nil
}

func (s *Service) changeMovieMatch(ctx context.Context, titleID int64, id string, by domain.Actor) error {
	m, err := s.Metadata.Movie(ctx, id)
	if err != nil {
		return err
	}
	if m.IDs["tmdb"] == "" {
		return ErrNoMetadataIDs
	}
	var anime []string
	if slices.Contains(m.Genres, "Animation") {
		anime = s.AnimeAliases(ctx, "movie", m.IDs["tmdb"], m.Name)
	}
	unlock, err := s.Store.LockFilesCtx(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	now := s.now()
	var was, t mediafiles.Title
	var opened, closed []int64
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if on, err := OnNeverAdd(ctx, tx, m.IDs["tmdb"]); err != nil {
			return err
		} else if on {
			return ErrNeverAdd
		}
		var dup int64
		var err error
		if was, t, dup, err = s.StartMatchTx(ctx, tx, titleID, m.IDs, by); err != nil {
			return err
		} else if dup != 0 {
			return &AlreadyAddedError{TitleID: dup}
		}
		if err := syncMovieCollection(ctx, tx, titleID, m); err != nil {
			return err
		}
		t.Aliases = append(t.Aliases, anime...)
		applyMovie(&t, m, now)
		t.RefreshedAt = &now
		t.GateDriver, t.GateOpensAt = Gate(t.ReleaseGate, t.GateDelayDays, DatesOf(t))
		if err := database.Update(tx, "titles", &t, by); err != nil {
			return err
		}
		if t.Original() != was.Original() {
			if err := mediafiles.RepickMainAudioTx(ctx, tx, t, now, by); err != nil {
				return err
			}
		}
		if m.Runtime > 0 {
			if err := mediafiles.SetMovieRuntimeTx(ctx, tx, titleID, m.Runtime); err != nil {
				return err
			}
		}
		if err := RecheckGoodEnoughTx(ctx, tx, titleID, by); err != nil {
			return err
		}
		opened, closed, err = applyGateTx(ctx, tx, t, now, by)
		return err
	})
	if err != nil {
		return err
	}
	// Saved: what follows happens even when the person closes the page.
	ctx = context.WithoutCancel(ctx)
	s.CachePoster(ctx, titleID, m.Poster, by)
	s.MatchChanged(ctx, was, t, by)
	s.gateEvents(ctx, t, opened, closed, by, nil)
	return nil
}

// changeArtistMatch swaps the artist's albums for the new artist's. Every
// track file becomes a found file; once the refresh Job has read the new
// tracks, the files are placed again by their tags and names.
func (s *Service) changeArtistMatch(ctx context.Context, titleID int64, id string, by domain.Actor) error {
	mbid, ok := ArtistMBID(id)
	if !ok {
		return ErrBadArtistID
	}
	p, err := s.artists()
	if err != nil {
		return err
	}
	a, err := p.Artist(ctx, mbid)
	if err != nil {
		return err
	}
	unlock, err := s.Store.LockFilesCtx(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	now := s.now()
	var was, t mediafiles.Title
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if on, err := ArtistOnNeverAdd(ctx, tx, a.MBID); err != nil {
			return err
		} else if on {
			return ErrArtistNeverAdd
		}
		var dup int64
		var err error
		if was, t, dup, err = s.StartMatchTx(ctx, tx, titleID, map[string]string{"musicbrainz": a.MBID}, by); err != nil {
			return err
		} else if dup != 0 {
			return &ArtistAlreadyAddedError{TitleID: dup}
		}
		if _, err := mediafiles.FreeFilesTx(ctx, tx, titleID, func(mediafiles.File) bool { return true }, now, by); err != nil {
			return err
		}
		albums, err := database.Select[mediafiles.Part](ctx, tx, "parts", "title_id = ? AND kind = 'album'", titleID)
		if err != nil {
			return err
		}
		for i := range albums {
			if _, err := removeAlbumTx(tx, &albums[i], now, by); err != nil {
				return err
			}
		}
		applyArtist(&t, a)
		if err := database.Update(tx, "titles", &t, by); err != nil {
			return err
		}
		choice := ""
		if t.AlbumChoice != nil {
			choice = *t.AlbumChoice
		}
		_, err = syncAlbumsTx(ctx, tx, t, a, choice, now, by)
		return err
	})
	if err != nil {
		return err
	}
	// Saved: what follows happens even when the person closes the page. The
	// artist reads as never fetched until the refresh has placed its files, so
	// a stop before then is made up for by the next scheduled refresh.
	ctx = context.WithoutCancel(ctx)
	s.MatchChanged(ctx, was, t, by)
	key := strconv.FormatInt(titleID, 10)
	subject := &domain.Subject{Type: "title", ID: titleID}
	if _, _, err := s.Queue.Enqueue(ctx, KindArtistPictures, subject, nil, KindArtistPictures+":"+key+":match", by); err != nil {
		log.Printf("library: queue pictures for artist %d: %v", titleID, err)
	}
	// Its own key: a refresh already running may be reading the old artist.
	_, _, err = s.Queue.Enqueue(ctx, KindRefreshTitle, subject, map[string]any{"then": []any{KindScanTitle}, "new": true}, "refresh_title:"+key+":match", by)
	return err
}
