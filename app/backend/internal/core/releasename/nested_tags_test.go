package releasename

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// Tags inside tags are taken out once, so a long made-up name can't keep the
// reader busy.
func TestParseNestedTags(t *testing.T) {
	const n = 4000
	var many strings.Builder
	for i := range n {
		fmt.Fprintf(&many, "{edition-Extended %d}{tmdb-%d}", i, i)
	}
	for _, name := range []string{
		"Movie 2020 " + many.String() + " 1080p BluRay-GRP",
		"Movie 2020 " + strings.Repeat("{edition-", n) + "x" + strings.Repeat("}", n) + " 1080p BluRay-GRP",
		"Movie 2020 " + strings.Repeat("{tmdb-", n) + "1" + strings.Repeat("}", n) + " 1080p BluRay-GRP",
		"Movie 2020 " + strings.Repeat("[tmdb-", n) + "1" + strings.Repeat("2]", n) + " 1080p BluRay-GRP",
		"Movie 2020 " + strings.Repeat("{edition-{tmdb-", n/2) + "1" + strings.Repeat("}}", n/2) + " 1080p BluRay-GRP",
	} {
		start := time.Now()
		p := Parse(name, Hints{})
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("%.30s…: %v", name, d)
		}
		if p.Original != name || p.Group.Value != "GRP" {
			t.Errorf("%.30s…: group %q", name, p.Group.Value)
		}
	}
	for _, name := range []string{"Movie (2020) {edition-Final Cut} {tmdb-1} [Bluray-1080p]-GRP", "Movie (2020) [imdbid-tt0083658] {edition-Final Cut} 1080p BluRay-GRP {tvdb-2}"} {
		if p := Parse(name, Hints{}); p.Title.Value != "Movie" || p.Year.Value != 2020 || p.Group.Value != "GRP" || p.Resolution.Value != 1080 || !slices.Equal(p.Edition, []string{"Final Cut"}) || p.Original != name {
			t.Errorf("%q: %q %d %q %v", name, p.Title.Value, p.Year.Value, p.Group.Value, p.Edition)
		}
	}
	// An ID tag or an empty edition tag changes nothing about the editions.
	for _, name := range []string{"Movie 2020 Extended Remastered 1080p {tmdb-1}", "Movie 2020 Extended Remastered {edition-} 1080p"} {
		if p := Parse(name, Hints{}); len(p.Edition) != 2 {
			t.Errorf("%q: editions %v", name, p.Edition)
		}
	}
}
