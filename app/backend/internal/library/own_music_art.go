package library

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// OwnMusicArt resolves image URLs directly from the public music sources.
type OwnMusicArt struct {
	Enabled func() bool
	Artists metadata.ArtistIDSource
	Deezer  *metadata.ArtistImages
}

func (a OwnMusicArt) On() bool {
	return a.Enabled != nil && a.Enabled()
}

// OwnMusicPicture stores the linked Deezer photo or Cover Art Archive image.
func (s *Service) OwnMusicPicture(ctx context.Context, kind, mbid string) (string, error) {
	if !s.OwnArt.On() || s.Artwork == nil || !metadata.ValidMBID(mbid) {
		return "", ErrArtworkURL
	}
	if name, ok := s.StoredOwnMusicPicture(ctx, kind, mbid); ok && kind == "artist" {
		return name, nil
	}
	var src string
	switch kind {
	case "artist":
		if s.OwnArt.Artists == nil || s.OwnArt.Deezer == nil {
			return "", ErrArtworkURL
		}
		ids, err := s.OwnArt.Artists.ArtistIDs(ctx, mbid)
		if err != nil {
			return "", err
		}
		if ids.Deezer <= 0 {
			return "", ErrArtworkRejected
		}
		src, err = s.OwnArt.Deezer.ArtistPicture(ctx, ids.Deezer)
		if err != nil {
			return "", err
		}
		if src == "" {
			return "", ErrArtworkRejected
		}
	case "album":
		src = ownAlbumCover(mbid)
	default:
		return "", ErrArtworkURL
	}
	name, err := s.Artwork.Fetch(ctx, src)
	if err == nil && kind == "artist" && s.Store != nil {
		// Kept so the photo answers from disk after a restart or while Deezer is down.
		now := time.Now()
		_ = metadata.LookupCache{Store: s.Store}.Put(ctx, ownArtistKey(mbid), []byte(src), now, now.Add(ownArtistKeep))
	}
	return name, err
}

// ownArtistKeep is how long a found artist photo address is used before Deezer is asked again.
const ownArtistKeep = 30 * 24 * time.Hour

func ownArtistKey(mbid string) string { return "ownart|artist|" + strings.ToLower(mbid) }

func ownAlbumCover(mbid string) string {
	return metadata.CoverArtArchive + "/release-group/" + strings.ToLower(mbid) + "/front-500"
}

// StoredOwnMusicPicture answers a picture already on disk without asking any source.
func (s *Service) StoredOwnMusicPicture(ctx context.Context, kind, mbid string) (string, bool) {
	if !s.OwnArt.On() || s.Artwork == nil || !metadata.ValidMBID(mbid) {
		return "", false
	}
	var src string
	switch kind {
	case "album":
		src = ownAlbumCover(mbid)
	case "artist":
		if s.Store == nil {
			return "", false
		}
		b, ok, err := metadata.LookupCache{Store: s.Store}.Get(ctx, ownArtistKey(mbid), time.Now())
		if err != nil || !ok {
			return "", false
		}
		src = string(b)
	default:
		return "", false
	}
	name := ArtworkName(src)
	if _, ok := s.Artwork.Path(name); !ok {
		return "", false
	}
	return name, true
}

var archiveCoverServer = regexp.MustCompile(`^(ia[0-9]+\.us|dn[0-9]+\.ca)\.archive\.org$`)

// archiveCoverHost matches the numbered image servers used for cover redirects.
func archiveCoverHost(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil && archiveCoverServer.MatchString(u.Host)
}
