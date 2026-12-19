package main

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
)

// newCleanup builds the clean-up rules runner over the modules it needs and
// registers its daily run; the Plex label comes once media servers start.
func newCleanup(s *database.Store, q *jobs.Queue, lib *library.Service) *mediaservers.Cleanup {
	c := &mediaservers.Cleanup{Store: s, Remove: lib.Remove, RemoveEpisodes: lib.RemoveEpisodes,
		AskedBy:     func(ctx context.Context) (map[int64][]int64, error) { return requests.AskersByTitle(ctx, s.Read()) },
		OpenAsks:    func(ctx context.Context) (map[int64]bool, error) { return requests.OpenAskTitles(ctx, s.Read()) },
		Downloading: func(ctx context.Context) (map[int64]bool, error) { return downloads.TitlesDownloading(ctx, s.Read()) }}
	q.Handle(mediaservers.KindCleanupRules, c.Handle)
	return c
}
