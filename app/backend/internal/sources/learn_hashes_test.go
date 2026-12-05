package sources

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func hashless(n, claimed int) found {
	return found{item: Item{Title: fmt.Sprint("r", n), Protocol: "torrent", Seeders: ptr(claimed), Link: fmt.Sprintf("http://prowlarr.local/%d/download", n)}}
}

type linkLog struct {
	mu    sync.Mutex
	links []string
}

func (l *linkLog) add(s string) { l.mu.Lock(); l.links = append(l.links, s); l.mu.Unlock() }

func scrapeSaying(real map[string]int) ScrapeFunc {
	return func(_ context.Context, _, hashes []string) []map[string]ScrapeCounts {
		m := map[string]ScrapeCounts{}
		for _, h := range hashes {
			if n, ok := real[h]; ok {
				m[h] = ScrapeCounts{Seeders: n, Leechers: 1, Completed: 5}
			}
		}
		return []map[string]ScrapeCounts{m}
	}
}

func TestLearn_HashFromLinkThenRealSeeders(t *testing.T) {
	h := hashN(21)
	s := &Searcher{
		LinkHash: func(context.Context, string, domain.Source) (string, bool, error) { return h, false, nil },
		Scrape:   scrapeSaying(map[string]int{h: 9}),
	}
	all := []found{hashless(1, 203)}
	s.realSeeders(context.Background(), all)
	it := all[0].item
	if it.InfoHash != h || *it.Seeders != 9 || it.ClaimedSeeders == nil || *it.ClaimedSeeders != 203 {
		t.Fatalf("item %+v", it)
	}
}

func TestLearn_PrivateAndFailedLinksKeepSiteNumber(t *testing.T) {
	s := &Searcher{
		LinkHash: func(_ context.Context, l string, _ domain.Source) (string, bool, error) {
			if l == "http://prowlarr.local/1/download" {
				return hashN(30), true, nil // private
			}
			return "", false, errors.New("refused")
		},
		Scrape: scrapeSaying(map[string]int{hashN(30): 1}),
	}
	all := []found{hashless(1, 80), hashless(2, 70)}
	s.realSeeders(context.Background(), all)
	for _, f := range all {
		if f.item.InfoHash != "" || *f.item.Seeders == 1 {
			t.Fatalf("changed: %+v", f.item)
		}
	}
}

func TestLearn_OnlyTheTwelveHighestClaimsAreRead(t *testing.T) {
	var lg linkLog
	s := &Searcher{LinkHash: func(_ context.Context, l string, _ domain.Source) (string, bool, error) {
		lg.add(l)
		return "", false, errors.New("no")
	}}
	var all []found
	for i := 0; i < 15; i++ {
		all = append(all, hashless(i, 100+i)) // 0..2 have the lowest claims
	}
	s.learnHashes(context.Background(), all)
	if len(lg.links) != 12 {
		t.Fatalf("read %d links, want 12", len(lg.links))
	}
	for _, l := range lg.links {
		for _, low := range []int{0, 1, 2} {
			if l == fmt.Sprintf("http://prowlarr.local/%d/download", low) {
				t.Fatalf("read a low-claim link: %s", l)
			}
		}
	}
}

func TestLearn_SkipsListingsThatHaveAHashOrNoHTTPLink(t *testing.T) {
	var lg linkLog
	s := &Searcher{LinkHash: func(_ context.Context, l string, _ domain.Source) (string, bool, error) {
		lg.add(l)
		return "", false, errors.New("no")
	}}
	a := hashless(1, 5)
	a.item.InfoHash = hashN(40)
	b := hashless(2, 5)
	b.item.Link = "magnet:?xt=urn:btih:" + hashN(41)
	c := hashless(3, 5)
	c.item.Protocol = "usenet"
	d := hashless(4, 5)
	d.item.Link = ""
	s.learnHashes(context.Background(), []found{a, b, c, d})
	if len(lg.links) != 0 {
		t.Fatalf("read %v", lg.links)
	}
}

func TestLearn_SlowLinkPastTheBudgetDoesNotHoldUpTheRest(t *testing.T) {
	old := learnBudget
	learnBudget = 300 * time.Millisecond
	t.Cleanup(func() { learnBudget = old })
	fast := hashN(50)
	s := &Searcher{
		LinkHash: func(ctx context.Context, l string, _ domain.Source) (string, bool, error) {
			if l == "http://prowlarr.local/1/download" {
				<-ctx.Done()
				return "", false, ctx.Err()
			}
			return fast, false, nil
		},
		Scrape: scrapeSaying(map[string]int{fast: 7}),
	}
	all := []found{hashless(1, 300), hashless(2, 200)}
	start := time.Now()
	s.realSeeders(context.Background(), all)
	if time.Since(start) > 3*time.Second {
		t.Fatalf("waited %s", time.Since(start))
	}
	if all[0].item.InfoHash != "" || *all[0].item.Seeders != 300 {
		t.Fatalf("slow item changed: %+v", all[0].item)
	}
	if *all[1].item.Seeders != 7 {
		t.Fatalf("fast item: %+v", all[1].item)
	}
}

func TestLearn_NoLinkHashFuncLeavesListingsAlone(t *testing.T) {
	all := []found{hashless(1, 80)}
	(&Searcher{Scrape: scrapeSaying(nil)}).realSeeders(context.Background(), all)
	if all[0].item.InfoHash != "" {
		t.Fatal("learned a hash with no LinkHash")
	}
}

// Knaben through Prowlarr: no infohash attribute, and the link is Prowlarr's download address, which redirects to a magnet.
func TestLearn_KnabenThroughProwlarrWithoutHash(t *testing.T) {
	h := hashN(60)
	link := "http://gluetun:9696/2/download?apikey=K&link=QVFyZWk&file=Hotel+Transylvania+The+Series+S02E26"
	var asked string
	s := &Searcher{
		LinkHash: func(_ context.Context, l string, _ domain.Source) (string, bool, error) {
			asked = l
			return h, false, nil
		},
		Scrape: scrapeSaying(map[string]int{h: 0}),
	}
	all := []found{{item: Item{Title: "Hotel", Protocol: "torrent", Seeders: ptr(4), Link: link}}}
	s.realSeeders(context.Background(), all)
	it := all[0].item
	if asked != link || it.InfoHash != h || *it.Seeders != 0 {
		t.Fatalf("asked %q, item %+v", asked, it)
	}
}

func TestLearn_MagnetOnlyListingNeedsNoDownload(t *testing.T) {
	h := hashN(61)
	s := &Searcher{
		LinkHash: func(context.Context, string, domain.Source) (string, bool, error) {
			t.Fatal("read a link that already is a magnet")
			return "", false, nil
		},
		Scrape: scrapeSaying(map[string]int{h: 2}),
	}
	all := []found{{item: Item{Title: "m", Protocol: "torrent", Seeders: ptr(50), Link: "MAGNET:?dn=x&xt=urn:btih:" + strings.ToUpper(h) + "&tr=udp%3A%2F%2Ft.example%3A80"}}}
	s.realSeeders(context.Background(), all)
	if *all[0].item.Seeders != 2 {
		t.Fatalf("seeders %d", *all[0].item.Seeders)
	}
}
