package main

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/health"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// startTrailers feeds the trailers health check from HolyArrs's own
// YouTube reader: the different titles and music videos that failed since
// the last good lookup, as kept before a restart (read here, at start).
// With trailer autoplay off nothing is looked up, so the check is off too
// rather than showing a kept failure nothing can clear.
func startTrailers(t *metadata.Trailers, he *health.Engine) {
	_ = t.ReaderState()
	he.Trailers = func(ctx context.Context) health.Trailers {
		s := t.ReaderState()
		return health.Trailers{On: t.On(ctx), Failed: s.Videos, LastGood: s.LastGood, LastReason: string(s.LastReason)}
	}
}

// savedWiring joins saved trailers to the trailer reader: the job must be
// known before the queue starts, the reader comes with the routes.
type savedWiring struct {
	files    *mediafiles.SavedTrailers
	trailers atomic.Pointer[metadata.Trailers]
}

func newSavedTrailers(s *database.Store, q *jobs.Queue, pc *parts.Control) *savedWiring {
	w := &savedWiring{}
	w.files = &mediafiles.SavedTrailers{Store: s, Source: w, KindOn: func(kind string) bool {
		if kind == "show" {
			return pc.On(parts.Shows)
		}
		return pc.On(parts.Movies)
	}}
	w.files.Register(q)
	return w
}

// loop gives the reader to saved trailers and answers their loop.
func (w *savedWiring) loop(t *metadata.Trailers) jobs.Loop {
	w.trailers.Store(t)
	return w.files.Loop()
}

// Save saves through the reader, once there is one.
func (w *savedWiring) Save(ctx context.Context, kind, id, lang string, maxHeight int, dest string) (metadata.SavedTrailer, error) {
	t := w.trailers.Load()
	if t == nil {
		return metadata.SavedTrailer{}, errors.New("still starting")
	}
	return t.Save(ctx, kind, id, lang, maxHeight, dest)
}
