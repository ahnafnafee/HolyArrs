package discover

import (
	"context"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// pagesLister serves numbered pages of a list that has pages pages; every
// other title is in Russian and every third scores 9.
type pagesLister struct {
	pages int
	asked int
}

func (p *pagesLister) ExplorePage(_ context.Context, kind, _ string, q url.Values) ([]metadata.DiscoverItem, int, error) {
	p.asked++
	n, _ := strconv.Atoi(q.Get("page"))
	var out []metadata.DiscoverItem
	for i := range 20 {
		id := n*100 + i
		it := metadata.DiscoverItem{TMDBID: strconv.Itoa(id), Kind: kind, Lang: "en", VoteAverage: 6, Popularity: float64(1000 - id)}
		if i%2 == 0 {
			it.Lang = "ru"
		}
		if i%3 == 0 {
			it.VoteAverage = 9
		}
		out = append(out, it)
	}
	return out, p.pages, nil
}

func (p *pagesLister) ExploreList(context.Context, string, string, url.Values) ([]metadata.DiscoverItem, error) {
	return nil, nil
}
func (p *pagesLister) PersonCredits(context.Context, string) ([]metadata.DiscoverItem, error) {
	return nil, nil
}
func (p *pagesLister) GenreID(context.Context, string, string) (int64, error) { return 35, nil }

func TestCatalogReadFiltersAndPages(t *testing.T) {
	t.Parallel()
	l := &pagesLister{pages: 50}
	f := catalogFilter{sw: "movies", sort: "popular", max: 8, noLangs: []string{"ru"}}
	got, next, err := catalogRead(context.Background(), l, l, f, []string{"movie"}, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range got {
		if it.Lang == "ru" || it.VoteAverage > 8 {
			t.Fatalf("filtered title kept: %+v", it)
		}
	}
	// 20 a page, 10 not Russian, of which 3 or 4 score 9: three pages for 18.
	if len(got) < catalogWant || next != 4 || l.asked != 3 {
		t.Fatalf("%d titles, next %d, %d reads", len(got), next, l.asked)
	}

	// Ten lists (two kinds, five languages): one page each, never more.
	l = &pagesLister{pages: 50}
	f = catalogFilter{sw: "all", sort: "popular", max: 10, langs: []string{"fr", "de", "it", "es", "ja"}}
	if _, _, err := catalogRead(context.Background(), l, l, f, []string{"movie", "show"}, 1, time.Now()); err != nil || l.asked != 10 {
		t.Fatalf("%d reads (%v)", l.asked, err)
	}

	// The last page ends the grid.
	l = &pagesLister{pages: 1}
	if _, next, _ := catalogRead(context.Background(), l, l, catalogFilter{sw: "movies", sort: "popular", max: 10}, []string{"movie"}, 1, time.Now()); next != 0 {
		t.Fatalf("next %d at the end", next)
	}
}
