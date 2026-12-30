package library

import (
	"context"
	"log"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// LostPicture is for a page that asks for a cache picture whose file is gone
// (the size cap or a clean-up dropped it, a restore left the cache behind).
// fetch gets that one picture again and answers its cache name now, "" when
// it can't; it is nil when no title shows the picture or its source is not
// known. have is set when the picture is already stored under another name:
// an artist's changes with the source's address, and the artist's next refresh saves it.
//
// A page view saves nothing on the title. A lost picture from a plugin stays
// lost on a movie or show; an artist shows the source's photo instead.
func (s *Service) LostPicture(ctx context.Context, name string) (have string, fetch func(context.Context) string) {
	if s.Artwork == nil || s.Store == nil || len(name) < 36 {
		return "", nil
	}
	t, ok, err := mediafiles.TitleShowingPicture(ctx, s.Store.Read(), name, artworkLink+name)
	if err != nil {
		log.Printf("library: lost picture %s: %v", name, err)
	}
	if err != nil || !ok {
		return "", nil
	}
	if t.Kind == "artist" {
		return s.lostArtistPicture(ctx, t)
	}
	// Only the poster that came from the saved address: another one (a
	// plugin's, one from Plex) can't be fetched from there.
	if t.Slot != "poster" || ArtworkName(t.PosterURL) != name {
		return "", nil
	}
	return "", func(ctx context.Context) string {
		got, _ := s.Artwork.Fetch(ctx, t.PosterURL) // not logged: a page may ask for hundreds
		return got
	}
}

func (s *Service) lostArtistPicture(ctx context.Context, t mediafiles.ShownPicture) (have string, fetch func(context.Context) string) {
	own := s.OwnArt.On()
	// Only the metadata server has backdrops and logos.
	if !metadata.ValidMBID(t.MusicBrainz) || own && t.Slot != "poster" || !own && s.ImageServer == "" {
		return "", nil
	}
	if own {
		have, _ = s.StoredOwnMusicPicture(ctx, "artist", t.MusicBrainz)
		return have, func(ctx context.Context) string {
			got, _ := s.OwnMusicPicture(ctx, "artist", t.MusicBrainz)
			return got
		}
	}
	kind := map[string]string{"poster": "artist", "backdrop": "wide", "logo": "logo"}[t.Slot]
	src := s.serverPictureURL(kind, t.MusicBrainz)
	if n := ArtworkName(src); !s.Artwork.lost("poster:" + n) {
		have = n
	}
	return have, func(ctx context.Context) string {
		got, _ := s.Artwork.FetchStored(ctx, src, nil)
		return got
	}
}
