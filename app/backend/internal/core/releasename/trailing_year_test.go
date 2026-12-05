package releasename

import "testing"

// A year that ends the name, set apart by brackets or a dash, is the year;
// a bare one stays part of the title.
func TestParseTrailingYear(t *testing.T) {
	cases := []struct {
		name, title string
		year        int
	}{
		{"Some Movie (2003).avi", "Some Movie", 2003},
		{"Some Movie - 2003.avi", "Some Movie", 2003},
		{"Some Movie -  Part Two -  2003.avi", "Some Movie - Part Two", 2003},
		{"Some Movie (2003)", "Some Movie", 2003},
		{"Show Name 1984", "Show Name 1984", 0},
		{"Show Name 1984 (2020)", "Show Name 1984", 2020},
		{"Some Movie 2003.1080p.WEB-DL", "Some Movie", 2003},
	}
	for _, c := range cases {
		r := Parse(c.name, Hints{})
		if r.Title.Value != c.title || r.Year.Value != c.year {
			t.Errorf("%s: got title %q year %d, want %q %d", c.name, r.Title.Value, r.Year.Value, c.title, c.year)
		}
	}
}
