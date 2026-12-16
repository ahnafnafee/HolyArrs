package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Pictures shared with a media server: what a title shows now, and a media
// server's picture put on a title.

const artworkLink = "/api/v1/artwork/"

// TitlePicture is a title's poster or backdrop as shown now: mark names it
// (it changes when the picture does; "" when there is none) and read gives
// its bytes, at full size where the source has one.
func (s *Service) TitlePicture(ctx context.Context, titleID int64, kind string) (mark string, read func(context.Context) ([]byte, error), err error) {
	if s.Artwork == nil {
		return "", nil, nil
	}
	var art []string
	var backdrop, poster string
	if art, err = mediafiles.TitleArtwork(ctx, s.Store.Read(), titleID); err != nil {
		return "", nil, err
	}
	if backdrop, poster, err = mediafiles.TitleImageLinks(ctx, s.Store.Read(), titleID); err != nil {
		return "", nil, err
	}
	name, src := "", backdrop
	if kind == "poster" {
		src = ""
		for _, a := range art {
			if n, ok := strings.CutPrefix(a, "poster:"); ok {
				name = n
				break
			}
		}
		// The address counts only while the stored poster is the one from
		// it, not one a plugin put in its place.
		if poster != "" && name == ArtworkName(poster) {
			src = poster
		}
	} else if n, ok := strings.CutPrefix(backdrop, artworkLink); ok {
		name, src = n, ""
	}
	// A stored picture that is gone (a restore leaves the cache behind)
	// counts as none, so it is copied again.
	if src == "" && name != "" {
		if _, ok := s.Artwork.Path(name); !ok {
			name = ""
		}
	}
	if src == "" && name == "" {
		return "", nil, nil
	}
	mark = src
	if mark == "" {
		mark = name
	}
	return mark, func(ctx context.Context) ([]byte, error) {
		file := name
		if src != "" {
			full := strings.Replace(src, "/t/p/w342/", "/t/p/original/", 1)
			got, err := s.Artwork.Fetch(ctx, full)
			if err != nil && name == "" {
				return nil, err
			}
			if err == nil {
				file = got
			}
		}
		p, ok := s.Artwork.Path(file)
		if !ok {
			return nil, errors.New("the picture is not stored")
		}
		return os.ReadFile(p)
	}, nil
}

// SetServerPicture stores a media server's picture as a title's poster or
// backdrop and answers its stored name. No notice goes out: a first pass
// changes a whole Library's covers at once.
func (s *Service) SetServerPicture(ctx context.Context, titleID int64, kind string, pic []byte, by domain.Actor) (string, error) {
	name, err := s.keepPicture(pic)
	if err != nil {
		return "", err
	}
	now := database.FormatTime(s.now())
	return name, s.Store.Write(ctx, func(tx *sql.Tx) error {
		// Unpin the picture this one replaces, or it would be put back.
		if err := unpinArtwork(ctx, tx, titleID, kind); err != nil {
			return err
		}
		if kind == "backdrop" {
			return mediafiles.SetTitleBackdrop(ctx, tx, titleID, artworkLink+name, now, ActorText(by))
		}
		old, err := mediafiles.TitleArtwork(ctx, tx, titleID)
		if err != nil {
			return err
		}
		art := []string{"poster:" + name}
		for _, a := range old {
			if strings.Contains(a, ":") && !strings.HasPrefix(a, "poster:") {
				art = append(art, a)
			}
		}
		raw, _ := json.Marshal(art)
		if err := mediafiles.SetTitleArtwork(ctx, tx, titleID, string(raw), now, ActorText(by)); err != nil {
			return err
		}
		// The metadata source's address no longer names the poster shown
		// (the old-app API and outside services read it).
		return mediafiles.ClearPosterURL(ctx, tx, titleID)
	})
}
