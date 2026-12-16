package metadata

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata/youtube"
)

// Saved trailers: a title's trailer written into its folder as one MP4, for
// media servers to play. Only when the install turned it on, or someone
// asked for one title's trailer.

// SavedTrailer is what was written.
type SavedTrailer struct {
	Key    string
	Height int
	// Lang is the sound's language, "" when the video has only one.
	Lang string
}

// Save writes the title's trailer (kind movie or show, its TMDB id) to dest,
// in lang where the video has it, with a picture up to maxHeight (as TVs
// count it: 1080 allows a 1920 wide picture). dest only appears once the
// whole file is written. ErrNoTrailer: the title has none; ErrNoStream:
// none of its trailers can be saved.
func (t *Trailers) Save(ctx context.Context, kind, id, lang string, maxHeight int, dest string) (SavedTrailer, error) {
	key, err := t.Key(ctx, kind, id, lang)
	if err != nil {
		return SavedTrailer{}, err
	}
	keys := append([]string{key}, t.moreKeys(ctx, kind, id, lang, key, time.Now())...)
	last := ErrNoStream
	for _, k := range keys {
		v, err := trailerReader.Addresses(ctx, k)
		if err != nil {
			if !youtube.ReasonOf(err).VideoReason() {
				return SavedTrailer{}, err
			}
			last = &TrailerMissed{Reason: youtube.ReasonOf(err), Key: k}
			continue
		}
		picture, sound, ok := pickSaved(v, lang, maxHeight)
		if !ok {
			continue
		}
		if err := writeTrailer(ctx, picture, sound, dest); err != nil {
			if ctx.Err() != nil {
				return SavedTrailer{}, err
			}
			// This video would fail the same way again (a refused or
			// unreadable file): it is this title's trouble, not YouTube's door.
			return SavedTrailer{}, fmt.Errorf("%w: %w", ErrNoStream, err)
		}
		return SavedTrailer{Key: k, Height: tvHeight(picture), Lang: sound.Lang}, nil
	}
	return SavedTrailer{}, last
}

// tvHeight is the picture's height as TVs count it: a wide film's 1920x818
// is 1080p.
func tvHeight(f youtube.Format) int { return max(f.Height, f.Width*9/16) }

// pickSaved chooses the largest H.264 picture within maxHeight and the best
// sound in lang (else the video's own track).
func pickSaved(v youtube.Video, lang string, maxHeight int) (picture youtube.Format, sound youtube.Sound, ok bool) {
	for _, f := range v.Formats {
		// Above 1080p YouTube has only AV1; it is taken only for 4K
		// settings, so smaller trailers stay H.264 that every TV plays.
		av1 := strings.Contains(f.MimeType, "av01") && tvHeight(f) > 1080
		if (!f.AVC && !av1) || f.Audio || tvHeight(f) > maxHeight || !Googlevideo(f.URL) {
			continue
		}
		if h, best := tvHeight(f), tvHeight(picture); h > best || (h == best && f.AVC && !picture.AVC) || (h == best && f.AVC == picture.AVC && f.Size > picture.Size) {
			picture = f
		}
	}
	rank := func(s youtube.Sound) int {
		switch {
		case lang != "" && s.Lang == lang:
			return 2
		case s.Default:
			return 1
		}
		return 0
	}
	found := false
	for _, s := range v.Sounds {
		if !Googlevideo(s.URL) {
			continue
		}
		if !found || rank(s) > rank(sound) || (rank(s) == rank(sound) && s.Bitrate > sound.Bitrate) {
			sound, found = s, true
		}
	}
	return picture, sound, picture.URL != "" && found
}

func writeTrailer(ctx context.Context, picture youtube.Format, sound youtube.Sound, dest string) error {
	var parts []string
	defer func() {
		for _, p := range parts {
			_ = os.Remove(p)
		}
	}()
	dropStaleParts(filepath.Dir(dest))
	// Hidden names beside dest: scans pass them by, and the last step is a
	// rename on the same disk.
	part := func(size int64, address string) (string, error) {
		f, err := os.CreateTemp(filepath.Dir(dest), ".holyarrs-trailer-*.tmp")
		if err != nil {
			return "", err
		}
		parts = append(parts, f.Name())
		if address != "" {
			err = youtube.Fetch(ctx, trailerProxyClient, address, size, f)
		}
		return f.Name(), errors.Join(err, f.Close())
	}
	p, err := part(picture.Size, picture.URL)
	if err != nil {
		return err
	}
	s, err := part(sound.Size, sound.URL)
	if err != nil {
		return err
	}
	out, err := part(0, "")
	if err != nil {
		return err
	}
	if err := youtube.Join(p, s, out); err != nil {
		return err
	}
	if err := os.Chmod(out, startup.Perm(0o666)); err != nil {
		return err
	}
	return os.Rename(out, dest)
}

// dropStaleParts removes what a download cut off by a crash left in dir.
func dropStaleParts(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if ok, _ := filepath.Match(".holyarrs-trailer-*.tmp", e.Name()); !ok {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
