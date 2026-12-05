package sources

import (
	"context"
	"testing"
)

func TestTrackerCheckOffAsksNoTracker(t *testing.T) {
	t.Setenv(trackerCheckEnv, "off")
	asked := 0
	s := &Searcher{Scrape: func(context.Context, []string, []string) []map[string]ScrapeCounts {
		asked++
		return nil
	}}
	seed := 203
	all := []found{{item: Item{Protocol: "torrent", Seeders: &seed, InfoHash: "0123456789abcdef0123456789abcdef01234567"}}}
	s.realSeeders(context.Background(), all)
	if asked != 0 || *all[0].item.Seeders != 203 {
		t.Fatalf("asked %d times, seeders %d; want 0 and the site's 203", asked, *all[0].item.Seeders)
	}
	t.Setenv(trackerCheckEnv, "")
	s.realSeeders(context.Background(), all)
	if asked == 0 {
		t.Fatal("with the check on, no tracker was asked")
	}
}
