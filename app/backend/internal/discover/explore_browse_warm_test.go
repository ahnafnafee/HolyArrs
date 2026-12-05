package discover

import (
	"testing"
	"time"

	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// A category opened from Browse uses the titles the warm-up already fetched,
// so it needs no outside call.
func TestBrowseWarmItems(t *testing.T) {
	h := &Handlers{}
	scifi, ok := engine.CategoryByID("scifi")
	if !ok {
		t.Skip("no scifi category")
	}
	other := engine.Category{ID: "other", Section: scifi.Section}
	got := []engine.Item{{TMDBID: "1", Kind: "movie", Name: "A"}}
	s := h.browseShare("movies", false, "")
	s.mu.Lock()
	s.res[scifi.Section] = []engine.CategoryResult{{Cat: other, Items: got}, {Cat: scifi, Items: got}}
	s.at[scifi.Section] = time.Now()
	s.mu.Unlock()
	t.Cleanup(func() { browseShares.Delete(h.browseShareKey("movies", false, "")) })

	cases := []struct {
		name string
		sw   string
		kid  bool
		max  string
		cat  engine.Category
		want bool
	}{
		{"warmed", "movies", false, "", scifi, true},
		{"other tab not warmed", "shows", false, "", scifi, false},
		{"rating limit not warmed", "movies", true, "PG", scifi, false},
		{"category not in section", "movies", false, "", engine.Category{ID: "nope", Section: scifi.Section}, false},
	}
	for _, c := range cases {
		items, ok := h.browseWarmItems(c.sw, c.kid, c.max, c.cat)
		if ok != c.want || (ok && len(items) != 1) {
			t.Errorf("%s: ok=%v items=%d, want ok=%v", c.name, ok, len(items), c.want)
		}
	}

	// A category that failed in the build (no titles) falls back to a live fetch.
	s.mu.Lock()
	s.res[scifi.Section] = []engine.CategoryResult{{Cat: scifi}}
	s.mu.Unlock()
	if _, ok := h.browseWarmItems("movies", false, "", scifi); ok {
		t.Error("failed category: want live fetch")
	}
}
