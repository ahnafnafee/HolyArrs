package main

import (
	"context"
	"log"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// startLibraryChores runs the Library's start-up chores: picture repairs,
// quality reads of moved-over files and the artist picture run.
func startLibraryChores(ctx context.Context, lib *library.Service, q *jobs.Queue) {
	// Once per install: grey stand-ins stored before they were refused are
	// removed, so the picture run below fetches the real ones.
	if n, err := lib.HealServerPlaceholders(ctx); err != nil || n > 0 {
		log.Printf("artwork: %d placeholder pictures removed, error %v", n, err)
	}
	// Once per install, in the background: files moved over from the old apps
	// get their quality read again, so good copies stop asking for a better one.
	go func() {
		if _, err := lib.RejudgeAdopted(ctx); err != nil {
			log.Printf("library: reading moved-over quality again: %v", err)
		}
	}()
	// Artists still without a picture get one soon after start, apart from
	// the slower MusicBrainz refresh.
	if _, _, err := q.Enqueue(ctx, library.KindArtistPictures, nil, map[string]any{"startup": true}, library.KindArtistPictures, domain.System); err != nil {
		log.Printf("queue %s: %v", library.KindArtistPictures, err)
	}
}
