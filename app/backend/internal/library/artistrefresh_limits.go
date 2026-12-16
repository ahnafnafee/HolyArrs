package library

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

type useCacheKey struct{}

// useCache lets a refresh read the lookup cache (the refresh right after an
// add: the add just fetched the same answers).
func useCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, useCacheKey{}, true)
}

// refusedAlbumsStop is how many albums in a row the server may turn down
// before the rest of a refresh waits for the next run.
const refusedAlbumsStop = 3

// chooseEditionWait bounds reading an album's Pressings while a person waits.
const chooseEditionWait = 45 * time.Second

// pressingsSoon reads an album's Pressings for someone waiting for the answer
// (approving a Request), so it ends sooner than a refresh's read.
func pressingsSoon(ctx context.Context, src metadata.ArtistProvider, album string) ([]metadata.Pressing, error) {
	ctx, cancel := context.WithTimeout(ctx, chooseEditionWait)
	defer cancel()
	return src.Pressings(ctx, album)
}

// usableCut says err comes with Pressings to use although the list is not
// whole. Editions that could not be read may be the official ones: when none
// that came has a status the artist counts, the album is asked again later
// instead of being taken for a bootleg.
func usableCut(ps []metadata.Pressing, err error, statuses []string) bool {
	if errors.Is(err, metadata.ErrEditionsLeftOut) {
		return slices.ContainsFunc(ps, func(p metadata.Pressing) bool { return slices.Contains(statuses, p.Status) })
	}
	return errors.Is(err, metadata.ErrListCut)
}

// serverRefused says the server, not the album, was the problem.
func serverRefused(err error) bool {
	return errors.Is(err, metadata.ErrServiceBusy) || errors.Is(err, metadata.ErrMusicBusy) ||
		errors.Is(err, metadata.ErrServiceUnavailable) || errors.Is(err, metadata.ErrMusicUnavailable)
}
