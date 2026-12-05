package releasename

import "testing"

// #1066: Russian trackers put the season number before "сезон".
func TestRussianSeasonNumberFirst(t *testing.T) {
	cases := []struct {
		name, title string
		season      int
	}{
		{"Полярный (6 сезон: 1-16 серии из 16) / 2025 / WEB-DL (1080p)", "Полярный", 6},
		{"Полярный / 6 сезон / 2025 / WEB-DL 1080p", "Полярный", 6},
		{"Полярный.2.Сезон.2021.WEB-DL.1080p", "Полярный", 2},
		{"Полярный (12 СЕЗОН) WEB-DL", "Полярный", 12},
		// unchanged forms
		{"Зачарованные / Charmed / Сезон: 1 / Серии: 1-22 (1998) WEB-DL 1080p", "Зачарованные / Charmed", 1},
		{"Полярный / Polyarnyy / Сезон: 6 / Серии: 1-16 из 16 [2025, WEB-DL 1080p]", "Полярный / Polyarnyy", 6},
		{"Polyarnyy.S06.2025.WEB-DL.1080p", "Polyarnyy", 6},
	}
	for _, c := range cases {
		p := Parse(c.name, Hints{Show: true})
		if p.Show == nil || len(p.Show.Seasons) != 1 || p.Show.Seasons[0] != c.season {
			t.Errorf("%q: want season %d, got %+v", c.name, c.season, p.Show)
			continue
		}
		if CleanName(p.Title.Value) != CleanName(c.title) {
			t.Errorf("%q: want title %q, got %q", c.name, c.title, p.Title.Value)
		}
	}
	// A year is not a season ("2025 сезон" never appears, but "25" must not
	// be cut out of a year), and a number inside a word is not either.
	for _, n := range []string{"Брат 2025 сезонный WEB-DL", "Сериал2сезон WEB-DL"} {
		if p := Parse(n, Hints{Show: true}); p.Show != nil && len(p.Show.Seasons) == 1 && (p.Show.Seasons[0] == 25 || p.Show.Seasons[0] == 2) {
			t.Errorf("%q: wrongly read season %v", n, p.Show.Seasons)
		}
	}
}
