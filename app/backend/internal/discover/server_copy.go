package discover

import (
	"context"
	"database/sql"
	"errors"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// serverCopyView is the quality a media server holds of a title that is not
// in the Library.
type serverCopyView struct {
	// Quality is the movie's, or the weakest episode's ("1080p · HEVC").
	Quality string `json:"quality"`
	// Upgrade: it, or some episode, is below good enough, so a better copy
	// can be asked for.
	Upgrade bool `json:"upgrade"`
}

// serverCopy judges the server's copy by the Pick rules a new title of this
// kind gets; nil when no server said what quality it holds.
func (h *Handlers) serverCopy(ctx context.Context, kind, tmdb string) (*serverCopyView, error) {
	db := h.Store.Read()
	copies, err := mediafiles.ServerCopies(ctx, db, kind, map[string]string{"tmdb": tmdb})
	if err != nil || len(copies) == 0 {
		return nil, err
	}
	rules, err := mediafiles.DefaultRules(ctx, db, kind)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // no default rules to judge by
	}
	if err != nil {
		return nil, err
	}
	t := mediafiles.Title{Kind: kind}
	var weakest mediafiles.ServerCopy
	out := &serverCopyView{}
	first := true
	low, season, episode := 0, 0, 0
	for k, c := range copies {
		// The lowest resolution, the earliest episode of equals.
		if n := c.Resolution(); first || n < low || n == low && (k[0] < season || k[0] == season && k[1] < episode) {
			weakest, low, season, episode, first = c, n, k[0], k[1], false
		}
		out.Upgrade = out.Upgrade || !c.GoodEnough(t, rules)
	}
	out.Quality = weakest.Words()
	return out, nil
}
