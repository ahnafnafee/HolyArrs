package discover

import (
	"strconv"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// Explore drops the titles of a part that is off (their title pages
// are off too); music and the kinds that are on stay.
func TestPartsOnPage(t *testing.T) {
	var items []engine.Item
	for i := 0; i < 12; i++ {
		id := strconv.Itoa(i)
		items = append(items, engine.Item{Kind: "movie", TMDBID: id}, engine.Item{Kind: "show", TMDBID: id}, engine.Item{Kind: "artist", TMDBID: id})
	}
	pg := engine.Page{Head: []engine.Row{{ID: "trending", Type: engine.TypeTrending, Items: items}}, Tail: []engine.Row{{ID: "t", Type: engine.TypeTrending, Items: items}}}
	// The Trending on streaming row comes empty and fills later; it stays.
	withTop := pg
	withTop.Head = append(append([]engine.Row{}, pg.Head...), engine.Row{ID: "top", Type: engine.TypeTopServices})
	count := func(pg engine.Page) map[string]int {
		n := map[string]int{}
		for _, rows := range [][]engine.Row{pg.Head, pg.Tail} {
			for _, r := range rows {
				for _, it := range r.Items {
					n[it.Kind]++
				}
			}
		}
		return n
	}
	for _, c := range []struct {
		off  parts.Part
		want map[string]int
	}{
		{"", map[string]int{"movie": 24, "show": 24, "artist": 24}},
		{parts.Shows, map[string]int{"movie": 24, "artist": 24}},
		{parts.Movies, map[string]int{"show": 24, "artist": 24}},
	} {
		h := &Handlers{Deps: Deps{PartOn: func(p parts.Part) bool { return p != c.off }}}
		out := h.partsOnPage(withTop)
		if len(out.Head) != 2 || out.Head[1].Type != engine.TypeTopServices {
			t.Errorf("%q off: the empty Trending on streaming row went: %v", c.off, out.Head)
		}
		got := count(out)
		if len(got) != len(c.want) || got["movie"] != c.want["movie"] || got["show"] != c.want["show"] || got["artist"] != c.want["artist"] {
			t.Errorf("%q off: %v, want %v", c.off, got, c.want)
		}
	}
}
