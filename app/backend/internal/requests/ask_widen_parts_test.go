package requests

import (
	"context"
	"slices"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A waiting show ask that someone adds to keeps everything already asked
// for: whole seasons, single episodes and future seasons alike.
func TestWaitingShowAskKeepsWhatWasAskedWhenItGrows(t *testing.T) {
	ep := []domain.AskEpisodes{{Season: 2, Episodes: []int{1}}}
	for _, c := range []struct {
		name          string
		first, second func(r *rig) (Result, error)
		seasons       []int
		eps           int
	}{
		{"a season, then an episode",
			func(r *rig) (Result, error) { return r.svc.AskShow(context.Background(), r.ana, "tmdb:100", []int{1}) },
			func(r *rig) (Result, error) {
				return r.svc.AskShowParts(context.Background(), r.bo, "tmdb:100", nil, ep)
			}, []int{1}, 1},
		{"an episode, then another season",
			func(r *rig) (Result, error) {
				return r.svc.AskShowParts(context.Background(), r.ana, "tmdb:100", nil, ep)
			},
			func(r *rig) (Result, error) { return r.svc.AskShow(context.Background(), r.bo, "tmdb:100", []int{1}) }, []int{1}, 1},
		{"an episode, then its whole season",
			func(r *rig) (Result, error) {
				return r.svc.AskShowParts(context.Background(), r.ana, "tmdb:100", nil, ep)
			},
			func(r *rig) (Result, error) { return r.svc.AskShow(context.Background(), r.bo, "tmdb:100", []int{2}) }, []int{2}, 0},
		{"a season, then the whole show",
			func(r *rig) (Result, error) { return r.svc.AskShow(context.Background(), r.ana, "tmdb:100", []int{1}) },
			func(r *rig) (Result, error) { return r.svc.AskShow(context.Background(), r.bo, "tmdb:100", nil) }, nil, 0},
		// Future seasons and picked parts have no shared form but the whole show.
		{"future seasons, then an episode",
			func(r *rig) (Result, error) {
				return r.svc.AskShowFutureOnly(context.Background(), r.ana, "tmdb:100")
			},
			func(r *rig) (Result, error) {
				return r.svc.AskShowParts(context.Background(), r.bo, "tmdb:100", nil, ep)
			}, nil, 0},
		{"future seasons, then a season",
			func(r *rig) (Result, error) {
				return r.svc.AskShowFutureOnly(context.Background(), r.ana, "tmdb:100")
			},
			func(r *rig) (Result, error) { return r.svc.AskShow(context.Background(), r.bo, "tmdb:100", []int{1}) }, nil, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := showRig(t)
			first, err := c.first(r)
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.second(r)
			if err != nil || got.Ask.ID != first.Ask.ID || !got.Joined {
				t.Fatalf("second ask %+v %v", got, err)
			}
			if !slices.Equal(got.Ask.Seasons, c.seasons) || len(got.Ask.Episodes) != c.eps || got.Ask.FutureOnly {
				t.Fatalf("seasons %v, episodes %v, future only %v; want seasons %v and %d episode entries",
					got.Ask.Seasons, got.Ask.Episodes, got.Ask.FutureOnly, c.seasons, c.eps)
			}
		})
	}
}

// Someone else can grow the ask to the whole show between the look and the
// write; what is added then must not shrink it.
func TestWidenPartsLeavesAWholeShowWhole(t *testing.T) {
	a := domain.Ask{Kind: "show", Seasons: []int{}, Episodes: []domain.AskEpisodes{}}
	widenParts(&a, []int{1}, []domain.AskEpisodes{{Season: 2, Episodes: []int{1}}})
	if !wholeShow(a) {
		t.Fatalf("seasons %v, episodes %v", a.Seasons, a.Episodes)
	}
}
