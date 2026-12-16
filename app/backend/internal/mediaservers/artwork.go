package mediaservers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Posters and backgrounds kept the same in Plex and HolyArrs, for movies
// and shows. The owner picks which side's pictures win; a picture is copied
// again only when that side's picture changes.

// The owner's choice.
const (
	ArtworkOff      = "off"
	ArtworkFromPlex = "from_plex" // HolyArrs shows Plex's pictures
	ArtworkToPlex   = "to_plex"   // Plex gets HolyArrs' pictures
)

const artworkKey = "plex_artwork" // in the "links" settings group

// ArtworkStore is the Library's pictures.
type ArtworkStore interface {
	TitlePicture(ctx context.Context, titleID int64, kind string) (mark string, read func(context.Context) ([]byte, error), err error)
	SetServerPicture(ctx context.Context, titleID int64, kind string, pic []byte, by domain.Actor) (name string, err error)
}

// ReadArtworkMode reads the owner's choice.
func ReadArtworkMode(ctx context.Context, q database.Querier) string {
	switch m := database.SettingOr(ctx, q, watchGroup, artworkKey, ArtworkOff); m {
	case ArtworkFromPlex, ArtworkToPlex:
		return m
	}
	return ArtworkOff
}

// SaveArtworkMode keeps the owner's choice. A change forgets what was
// copied, so HolyArrs' own pictures come back on the next refresh and the
// new direction copies everything once.
func SaveArtworkMode(ctx context.Context, s *database.Store, mode string, by domain.Actor) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if database.SettingOr(ctx, tx, watchGroup, artworkKey, ArtworkOff) == mode {
			return nil
		}
		if err := forgetArtwork(ctx, tx); err != nil {
			return err
		}
		return database.PutSetting(tx, watchGroup, artworkKey, mode, by, time.Now().UTC())
	})
}

// ArtworkPass copies the pictures that changed, in the chosen direction.
func (l *Linker) ArtworkPass(ctx context.Context) error {
	l.arting.Lock()
	defer l.arting.Unlock()
	mode := ReadArtworkMode(ctx, l.Store.Read())
	if mode == ArtworkOff || l.Art == nil {
		return nil
	}
	ms, err := enabledServers(ctx, l.Store.Read())
	if err != nil {
		return err
	}
	// From Plex, one picture wins per title: the first server's first copy.
	taken := map[string]bool{}
	var errs []error
	for _, m := range ms {
		if m.Kind != "plex" || m.TokenSecretID == nil {
			continue
		}
		if err := l.artworkServer(ctx, m, mode, taken); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Printf("media servers: %s: pictures: %v", m.Name, err)
			errs = append(errs, fmt.Errorf("%s: %w", m.Name, err))
		}
	}
	return errors.Join(errs...)
}

// artworkFails ends a server's pass after this many failures in a row: the
// server is down, not one picture bad.
const artworkFails = 5

func (l *Linker) artworkServer(ctx context.Context, m domain.MediaServer, mode string, taken map[string]bool) error {
	keys, err := mediafiles.TitlesBySourceID(ctx, l.Store.Read())
	if err != nil {
		return err
	}
	type found struct {
		it    plexItem
		title int64
	}
	var items []found
	if err := l.plexItems(ctx, m, keys, func(_ string, it plexItem, title int64) {
		items = append(items, found{it, title})
	}); err != nil {
		return err
	}
	done, err := artworkDone(ctx, l.Store.Read(), m.ID)
	if err != nil {
		return err
	}
	fails := 0
	var first error
	for _, f := range items {
		for _, kind := range []string{"poster", "backdrop"} {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			var err error
			if mode == ArtworkFromPlex {
				k := strconv.FormatInt(f.title, 10) + kind
				if taken[k] {
					continue
				}
				taken[k], err = l.fromPlex(ctx, m, f.it, f.title, kind, done)
			} else {
				err = l.toPlex(ctx, m, f.it, f.title, kind, done)
			}
			if err == nil {
				fails = 0
				continue
			}
			log.Printf("media servers: %s: %s of title %d: %v", m.Name, kind, f.title, err)
			if first == nil {
				first = err
			}
			if fails++; fails >= artworkFails {
				return first
			}
		}
	}
	return first
}

// fromPlex shows one Plex picture in HolyArrs; has says Plex has one.
func (l *Linker) fromPlex(ctx context.Context, m domain.MediaServer, it plexItem, title int64, kind string, done map[string]artworkRow) (has bool, err error) {
	path, size := it.thumb, "width=1000&height=1500"
	if kind == "backdrop" {
		path, size = it.art, "width=1920&height=1080"
	}
	if path == "" {
		return false, nil
	}
	if was, ok := done[it.ratingKey+"/"+kind]; ok && was.mark == path && was.title == title {
		shown, _, err := l.Art.TitlePicture(ctx, title, kind)
		if err != nil || shown == was.name {
			return true, err
		}
	}
	// Plex's own resizer keeps the picture small and always answers a JPEG.
	pic, err := l.do(ctx, m, http.MethodGet, "/photo/:/transcode?"+size+"&format=jpeg&url="+url.QueryEscape(path), nil)
	if err != nil {
		return true, err
	}
	name, err := l.Art.SetServerPicture(ctx, title, kind, pic, domain.System)
	if err != nil {
		return true, err
	}
	return true, markArtwork(ctx, l.Store, m.ID, it.ratingKey, kind, title, path, name, true)
}

// toPlex puts HolyArrs' picture on one Plex item.
func (l *Linker) toPlex(ctx context.Context, m domain.MediaServer, it plexItem, title int64, kind string, done map[string]artworkRow) error {
	mark, read, err := l.Art.TitlePicture(ctx, title, kind)
	if err != nil || mark == "" {
		return err
	}
	if was, ok := done[it.ratingKey+"/"+kind]; ok && was.mark == mark && was.title == title {
		return nil
	}
	pic, err := read(ctx)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(http.DetectContentType(pic), "image/") {
		return errors.New("the stored picture is not a picture")
	}
	to, field := "/posters", "thumb"
	if kind == "backdrop" {
		to, field = "/arts", "art"
	}
	if _, err := l.do(ctx, m, http.MethodPost, "/library/metadata/"+url.PathEscape(it.ratingKey)+to, pic); err != nil {
		return err
	}
	// Locked, as when picked by hand in Plex, so Plex's own metadata
	// refresh does not swap it back.
	q := url.Values{"type": {it.typ}, "id": {it.ratingKey}, field + ".locked": {"1"}}
	if _, err := l.do(ctx, m, http.MethodPut, "/library/sections/"+url.PathEscape(it.section)+"/all?"+q.Encode(), nil); err != nil {
		return err
	}
	return markArtwork(ctx, l.Store, m.ID, it.ratingKey, kind, title, mark, "", false)
}

// ArtworkSoon runs a pass now, in the background. Stop ends it; Wait waits
// for it.
func (l *Linker) ArtworkSoon() {
	if l.Paused {
		return
	}
	l.mu.Lock()
	if l.stopped {
		l.mu.Unlock()
		return
	}
	if l.stopArtwork != nil {
		l.stopArtwork()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	l.stopArtwork = cancel
	l.wg.Add(1)
	l.mu.Unlock()
	go func() {
		defer l.wg.Done()
		defer cancel()
		jobs.Guard("media_servers", func() {
			if err := l.ArtworkPass(ctx); err != nil && ctx.Err() == nil {
				log.Printf("media servers: pictures: %v", err)
			}
		})
	}()
}
