package releasename

import (
	"slices"
	"testing"
)

// Russian trackers write "01x01-08" with the Cyrillic letter "х", which
// looks the same as the Latin one.
func TestCrossWithCyrillicLetter(t *testing.T) {
	for _, c := range []struct {
		name, title string
		season      int
		episodes    []int
	}{
		{"Полярный / Polar Night [01х01-08 из 10] (2024) UHD WEB-DL 2160p | 4K | SDR", "Полярный / Polar Night", 1, []int{1, 2, 3, 4, 5, 6, 7, 8}},
		{"Полярный / Polar Night [02Х03 из 10] (2026) WEB-DLRip-AVC", "Полярный / Polar Night", 2, []int{3}},
		{"Polar Night 1х01х02 WEB-DL 1080p", "Polar Night", 1, []int{1, 2}},
		{"Polar Night 1х01-1х03 WEB-DL 1080p", "Polar Night", 1, []int{1, 2, 3}},
		// unchanged: the Latin letter
		{"Полярный / Polar Night [02x01-02 из 10] (2026) WEB-DLRip-AVC", "Полярный / Polar Night", 2, []int{1, 2}},
	} {
		p := Parse(c.name, Hints{Show: true})
		if p.Show == nil || !slices.Equal(p.Show.Seasons, []int{c.season}) || !slices.Equal(p.Show.Episodes, c.episodes) {
			t.Errorf("%q: want season %d episodes %v, got %+v", c.name, c.season, c.episodes, p.Show)
			continue
		}
		if CleanName(p.Title.Value) != CleanName(c.title) {
			t.Errorf("%q: want title %q, got %q", c.name, c.title, p.Title.Value)
		}
	}
	// Picture sizes and channel counts stay what they are.
	for _, n := range []string{"Polar Night 2024 1920х1080 WEB-DL", "Polar Night 2024 DDP 5.1х264 WEB-DL"} {
		if p := Parse(n, Hints{Show: true}); p.Show != nil && len(p.Show.Episodes) > 0 {
			t.Errorf("%q: wrongly read episodes %v", n, p.Show.Episodes)
		}
	}
	// A frame size with the Cyrillic letter is still a resolution.
	for _, n := range []string{"Polar Night [01х01-08 из 10] (2024) WEB-DL 1920х1080", "Polar Night 2024 1920Х1080 WEB-DL"} {
		if p := Parse(n, Hints{Show: true}); p.Resolution.Value != 1080 {
			t.Errorf("%q: want resolution 1080, got %+v", n, p.Resolution)
		}
	}
}
