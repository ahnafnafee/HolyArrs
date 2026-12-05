package sources

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	learnMost   = 12
	learnAtOnce = 4
)

// learnBudget is the time all the link reads together may take.
var learnBudget = 10 * time.Second

// learnHashes finds the info hash of torrent listings that gave none, by reading their link, so the seeder check can ask trackers about them. The sites that invent seeder counts are often these. The listings with the highest claimed counts go first, at most learnMost of them, learnAtOnce at a time, within learnBudget in all. A private torrent, a link that fails, or one that is too slow is left alone and keeps the site's number. all is changed in place.
func (s *Searcher) learnHashes(ctx context.Context, all []found) { s.learnTier(ctx, all, nil) }

// learnTier is learnHashes for the listings want accepts (all of them when want is nil); the cap of learnMost counts only those.
func (s *Searcher) learnTier(ctx context.Context, all []found, want func(int) bool) {
	if s.LinkHash == nil {
		return
	}
	var todo []int
	for i, f := range all {
		l := strings.ToLower(f.item.Link)
		if (want == nil || want(i)) && f.item.Protocol == "torrent" && listingHash(f.item.InfoHash, f.item.Link) == "" && (strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")) {
			todo = append(todo, i)
		}
	}
	claimed := func(i int) int {
		if p := all[i].item.Seeders; p != nil {
			return *p
		}
		return 0
	}
	sort.SliceStable(todo, func(a, b int) bool { return claimed(todo[a]) > claimed(todo[b]) })
	if len(todo) > learnMost {
		todo = todo[:learnMost]
	}
	if len(todo) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, learnBudget)
	defer cancel()
	sem := make(chan struct{}, learnAtOnce)
	var wg sync.WaitGroup
	for _, i := range todo {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			h, private, err := s.LinkHash(ctx, all[i].item.Link, all[i].src)
			if err != nil || private || len(h) != 40 {
				return
			}
			all[i].item.InfoHash = strings.ToLower(h)
		}()
	}
	wg.Wait()
}
