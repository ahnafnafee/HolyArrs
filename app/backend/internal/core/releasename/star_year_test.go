package releasename

import "testing"

// "*2005*": some anime names star the year; it still ends the title.
func TestStarredYear(t *testing.T) {
	r := Parse("[Grp] Gate of Embers *2005* [1080p]", Hints{})
	if r.Year.Value != 2005 || CleanName(r.Title.Value) != "grp gate of embers" {
		t.Fatalf("year %d title %q", r.Year.Value, r.Title.Value)
	}
}
