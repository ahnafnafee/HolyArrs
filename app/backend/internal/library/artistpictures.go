package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// KindArtistPictures fills missing artist pictures: one artist (queued
// right after an add) or, with no subject, every artist missing one (at
// start and on its 6-hour schedule). It never waits on MusicBrainz.
const KindArtistPictures = "artist_pictures"

// SourceServer identifies metadata-server artwork in a Job result.
const SourceServer = "holyarrs"

const sourceDeezer = "deezer"

// emptyArtwork matches a title with no artwork in SQL.
const emptyArtwork = "(artwork IS NULL OR artwork IN ('', '[]', 'null'))"

// FillArtistPictures fills what is missing of an artist's pictures and
// returns the source that filled the artwork ("" when none did or it was
// already there). The metadata server supplies photos, backgrounds and logos.
// In own keys mode Deezer supplies the linked artist photo. Missing pictures
// are retried on the next pass. Artwork, backdrop or logo already set is never
// replaced, unless its file is gone from the cache.
func (s *Service) FillArtistPictures(ctx context.Context, titleID int64, by domain.Actor) (string, error) {
	var t mediafiles.Title
	if err := database.Get(ctx, s.Store.Read(), "titles", titleID, &t); err != nil {
		return "", err
	}
	if t.Kind != "artist" {
		return "", ErrNotArtist
	}
	mbid := t.SourceIDs["musicbrainz"]
	// Artwork that is only a stand-in (a grey person, one flat colour) is
	// swapped for the server's photo, or removed when it has none.
	healed := StandInNone
	if s.artworkHasStandIn(t.Artwork) {
		var err error
		if healed, err = s.healArtistArt(ctx, titleID, t.Name, mbid, t.Artwork, by); err != nil {
			return "", err
		}
		if err := database.Get(ctx, s.Store.Read(), "titles", titleID, &t); err != nil {
			return "", err
		}
	}
	// A picture whose file is gone counts as missing. Its saved name goes only
	// when a new picture takes its place, so a failed fetch is tried again.
	was := t
	t.Artwork = slices.DeleteFunc(slices.Clone(t.Artwork), s.Artwork.lost)
	if s.Artwork.lost(t.Backdrop) {
		t.Backdrop = ""
	}
	if s.Artwork.lost(t.Logo) {
		t.Logo = ""
	}
	// A photo the server was just asked for is not asked for again in this run.
	needArt := !slices.ContainsFunc(t.Artwork, isPoster) && healed != StandInEmptied
	own := s.OwnArt.On()
	needWide := !own && (t.Backdrop == "" || t.Logo == "")
	if s.Artwork == nil || (!own && s.ImageServer == "") || !metadata.ValidMBID(mbid) || !needArt && !needWide {
		return "", nil
	}
	if needWide {
		wide, logo := "", ""
		if t.Backdrop == "" {
			wide = s.serverLink(ctx, titleID, "wide", mbid)
		}
		if t.Logo == "" {
			logo = s.serverLink(ctx, titleID, "logo", mbid)
		}
		if wide != "" || logo != "" {
			s.fillWide(ctx, was, mbid, wide, logo, by)
		}
	}
	filled := ""
	if healed == StandInReplaced {
		filled = SourceServer
	}
	if needArt {
		if name := s.artistPoster(ctx, titleID, mbid); name != "" && s.fillArt(ctx, was, mbid, name, by) {
			filled = SourceServer
		}
	}
	if own && filled != "" {
		filled = sourceDeezer
	}
	return filled, ctx.Err()
}

// artistPictureLost says a picture saved on an artist has no file any more.
func (s *Service) artistPictureLost(t mediafiles.Title) bool {
	return slices.ContainsFunc(t.Artwork, s.Artwork.lost) || s.Artwork.lost(t.Backdrop) || s.Artwork.lost(t.Logo)
}

// refreshArtistPictures is the picture part of an artist refresh: lost
// pictures are fetched again, a missing photo is filled.
func (s *Service) refreshArtistPictures(ctx context.Context, t mediafiles.Title, by domain.Actor) {
	if s.artistPictureLost(t) {
		if _, err := s.FillArtistPictures(ctx, t.ID, by); err != nil {
			log.Printf("library: lost pictures of artist %d: %v", t.ID, err)
		}
	} else if len(t.Artwork) == 0 {
		s.artistPicture(ctx, t, by)
	} else if s.artworkHasStandIn(t.Artwork) {
		// A stand-in saved earlier (a grey person, one flat colour) is swapped
		// for the server's photo now, or removed when it has none.
		if _, err := s.healArtistArt(ctx, t.ID, t.Name, t.SourceIDs["musicbrainz"], t.Artwork, by); err != nil {
			log.Printf("library: stand-in picture for artist %d: %v", t.ID, err)
		}
	}
}

func (s *Service) artistPoster(ctx context.Context, titleID int64, mbid string) string {
	if s.OwnArt.On() {
		name, _ := s.OwnMusicPicture(ctx, "artist", mbid)
		return name
	}
	if s.ImageServer == "" {
		return ""
	}
	return s.serverPicture(ctx, titleID, "artist", mbid)
}

// serverPictureURL is the metadata server's address for an artist's photo
// ("artist"), background ("wide") or logo, in the size kept here.
func (s *Service) serverPictureURL(kind, mbid string) string {
	file := map[string]string{"artist": "500.webp", "wide": "1920.webp", "logo": "1200.png"}[kind]
	return strings.TrimRight(s.ImageServer, "/") + "/" + kind + "/" + mbid + "/" + file
}

// serverPicture stores one of the metadata server's pictures of an artist
// and answers its cache name ("" when the server has not stored it yet; a
// redirect or stand-in is never kept).
func (s *Service) serverPicture(ctx context.Context, titleID int64, kind, mbid string) string {
	name, err := s.Artwork.FetchStored(ctx, s.serverPictureURL(kind, mbid), nil)
	if err != nil {
		log.Printf("library: %s picture for artist %d: %v", kind, titleID, err)
		return ""
	}
	return name
}

// serverLink is serverPicture as a local link.
func (s *Service) serverLink(ctx context.Context, titleID int64, kind, mbid string) string {
	if name := s.serverPicture(ctx, titleID, kind, mbid); name != "" {
		return "/api/v1/artwork/" + url.PathEscape(name)
	}
	return ""
}

// isPoster says an artwork entry is a poster; other kinds name themselves ("backdrop:").
func isPoster(a string) bool { return strings.HasPrefix(a, "poster:") || !strings.Contains(a, ":") }

// fillArt keeps a stored picture (its cache name) as the artwork if the
// artwork is still empty or what was read, and the title still is the artist it
// shows; it says whether the picture is now the artwork.
func (s *Service) fillArt(ctx context.Context, was mediafiles.Title, mbid, name string, by domain.Actor) bool {
	old, _ := json.Marshal(was.Artwork)
	art := []string{"poster:" + name}
	for _, a := range was.Artwork {
		if !isPoster(a) { // a plugin's background stays
			art = append(art, a)
		}
	}
	pics, _ := json.Marshal(art)
	var n int64
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec("UPDATE titles SET artwork = ?, updated_at = ?, updated_by = ? WHERE id = ? AND json_extract(source_ids, '$.musicbrainz') = ? AND (artwork = ? OR "+emptyArtwork+")",
			string(pics), database.FormatTime(s.now()), ActorText(by), was.ID, mbid, string(old))
		if err == nil {
			n, err = res.RowsAffected()
		}
		return err
	})
	if err != nil {
		log.Printf("library: picture for artist %d: %v", was.ID, err)
	}
	return n > 0
}

// fillWide keeps a backdrop and logo ("" changes nothing) where the artist
// has none yet or still has what was read, and the title still is that artist.
func (s *Service) fillWide(ctx context.Context, was mediafiles.Title, mbid, backdrop, logo string, by domain.Actor) {
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE titles SET backdrop = CASE WHEN ?1 != '' AND backdrop IN ('', ?2) THEN ?1 ELSE backdrop END,
			logo = CASE WHEN ?3 != '' AND logo IN ('', ?4) THEN ?3 ELSE logo END, updated_at = ?5, updated_by = ?6
			WHERE id = ?7 AND json_extract(source_ids, '$.musicbrainz') = ?8 AND ((?1 != '' AND backdrop IN ('', ?2)) OR (?3 != '' AND logo IN ('', ?4)))`,
			backdrop, was.Backdrop, logo, was.Logo, database.FormatTime(s.now()), ActorText(by), was.ID, mbid)
		return err
	})
	if err != nil {
		log.Printf("library: backdrop for artist %d: %v", was.ID, err)
	}
}

// ArtistPictures says what one picture run did: how many artists got
// artwork, from which source, and which artist from which source; and what
// the one-time stand-in repair did before it.
type ArtistPictures struct {
	Looked  int              `json:"looked"`
	Filled  int              `json:"filled"`
	Sources map[string]int   `json:"sources"`
	By      map[int64]string `json:"by_title"`
	StandIn StandInRepair    `json:"stand_in_repair"`
}

// FillAllArtistPictures fills every artist missing artwork (and its
// backdrop and logo on the way).
func (s *Service) FillAllArtistPictures(ctx context.Context, by domain.Actor, r *jobs.Run) (ArtistPictures, error) {
	out := ArtistPictures{Sources: map[string]int{}, By: map[int64]string{}}
	if s.Artwork == nil {
		return out, nil
	}
	// Once per install, before the empty ones are filled: an artist whose
	// picture is only a stand-in is given the real photo, or none.
	repair, err := s.RepairArtistStandIns(ctx, by)
	if err != nil {
		return out, err
	}
	out.StandIn = repair
	ts, err := database.Select[mediafiles.Title](ctx, s.Store.Read(), "titles", "kind = 'artist' AND state != 'removed' AND "+emptyArtwork+" ORDER BY sort_name, id")
	if err != nil {
		return out, err
	}
	for i, t := range ts {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if r != nil {
			_ = r.Progress(ctx, float64(i)/float64(len(ts)), fmt.Sprintf("pictures for artist %d of %d", i+1, len(ts)))
		}
		out.Looked++
		src, err := s.FillArtistPictures(ctx, t.ID, by)
		if err != nil && !errors.Is(err, ErrNotArtist) {
			return out, err
		}
		if src != "" {
			out.Filled++
			out.Sources[src]++
			out.By[t.ID] = src
		}
	}
	return out, nil
}

func (s *Service) handleArtistPictures(ctx context.Context, r *jobs.Run) error {
	by := JobActor(r)
	if sub := r.Job.Subject; sub != nil && sub.Type == "title" && sub.ID != 0 {
		src, err := s.FillArtistPictures(ctx, sub.ID, by)
		if err != nil {
			return err
		}
		r.SetResult(map[string]any{"title_id": sub.ID, "source": src})
		return nil
	}
	out, err := s.FillAllArtistPictures(ctx, by, r)
	if err != nil {
		return err
	}
	r.SetResult(map[string]any{"looked": out.Looked, "filled": out.Filled, "sources": out.Sources, "by_title": out.By, "stand_in_repair": out.StandIn})
	return nil
}
