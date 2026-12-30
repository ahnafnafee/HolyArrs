package mediafiles

import (
	"context"
	"math"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// PosterTitle is one entry of GET /api/v1/titles?newest=N.
type PosterTitle struct {
	ID      int64    `json:"id"`
	Kind    string   `json:"kind"`
	Artwork []string `json:"artwork"`
}

const newestPostersBatch = 100

// NewestPosters gives the last n movies and shows added that have a picture and
// that keep allows. It reads back from the newest title in small batches, so a
// big Library costs no more than a small one.
func NewestPosters(ctx context.Context, s *database.Store, n int, keep func(Title) bool) ([]PosterTitle, error) {
	out := []PosterTitle{}
	before := int64(math.MaxInt64)
	for {
		ts, err := database.Select[Title](ctx, s.Reader(ctx), "titles", "+kind IN ('movie','show') AND +state != 'removed' AND id < ? ORDER BY id DESC LIMIT ?", before, newestPostersBatch)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			if len(t.Artwork) == 0 || t.Artwork[0] == "" || !keep(t) {
				continue
			}
			out = append(out, PosterTitle{ID: t.ID, Kind: t.Kind, Artwork: artworkLinks(t.Artwork[:1])})
			if len(out) == n {
				return out, nil
			}
		}
		if len(ts) < newestPostersBatch {
			return out, nil
		}
		before = ts[len(ts)-1].ID
	}
}
