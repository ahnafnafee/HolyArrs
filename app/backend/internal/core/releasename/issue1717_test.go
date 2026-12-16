package releasename

import (
	"slices"
	"testing"
)

// #1717: Czech and Slovak put the season number before "série".
func TestCzechSeasonNumberFirst(t *testing.T) {
	cases := []struct {
		name, kind, title string
		seasons, episodes []int
	}{
		{"Invincible - 4 série [1080p]", KindSeasonPack, "Invincible", []int{4}, nil},
		{"Invincible - 1-3 série (CZ/EN)[1080p]", KindMultiSeason, "Invincible", []int{1, 2, 3}, nil},
		{"Invincible 1.-3. série [1080p]", KindMultiSeason, "Invincible", []int{1, 2, 3}, nil},
		{"Fallout 2. série (2025)(CZ/EN)[2160p][HDR10+/DV][HEVC]", KindSeasonPack, "Fallout", []int{2}, nil},
		{"Fallout 2.séria (SK)[1080p]", KindSeasonPack, "Fallout", []int{2}, nil},
		{"Fallout.2.serie.1080p.WEB-DL", KindSeasonPack, "Fallout", []int{2}, nil},
		{"Fallout - 2. SÉRIE [720p]", KindSeasonPack, "Fallout", []int{2}, nil},
		{"Fallout 2. sezóna 1080p", KindSeasonPack, "Fallout", []int{2}, nil},
		{"Fallout 2. série S02 (CZ)[1080p]", KindSeasonPack, "Fallout", []int{2}, nil},
		{"Fallout 2. série S02E05 [1080p]", KindEpisode, "Fallout", []int{2}, []int{5}},
		{"Fallout 2. série E05 [1080p]", KindEpisode, "Fallout", []int{2}, []int{5}},
		{"The 100 3. série [1080p]", KindSeasonPack, "The 100", []int{3}, nil},
		{"Fallout 2. série - 05 [1080p]", KindEpisode, "Fallout", []int{2}, []int{5}},
		{"Fallout 2. série 05. díl [1080p]", KindEpisode, "Fallout", []int{2}, []int{5}},
		{"Fallout 2. série díl 5 CZ", KindEpisode, "Fallout", []int{2}, []int{5}},
		{"Fallout 2.séria 5.časť SK", KindEpisode, "Fallout", []int{2}, []int{5}},
		{"Fallout 2. série 05 1080p", KindEpisode, "Fallout", []int{2}, []int{5}},
		{"Fallout 2. série 5.1 CZ 1080p", KindSeasonPack, "Fallout", []int{2}, nil},
		{"Fallout 2. série (1-8) 1080p", KindSeasonPack, "Fallout", []int{2}, nil},
		{"Fallout II. série 1080p", KindSeasonPack, "Fallout", []int{2}, nil},
		{"Ulice 3. řada 2024 CZ", KindSeasonPack, "Ulice", []int{3}, nil},
		{"Fallout Série 2 1080p", KindSeasonPack, "Fallout", []int{2}, nil},
		{"Fallout Sezóna 2 1080p", KindSeasonPack, "Fallout", []int{2}, nil},
		{"Studio 54 Serie 2 1080p", KindSeasonPack, "Studio 54", []int{2}, nil},
		{"Fallout 2. série 01-08 1080p", KindMultiEpisode, "Fallout", []int{2}, []int{1, 2, 3, 4, 5, 6, 7, 8}},
		{"Fallout 2. série E01-E03 1080p", KindMultiEpisode, "Fallout", []int{2}, []int{1, 2, 3}},
		{"Fallout 1. a 2. série 1080p", KindMultiSeason, "Fallout", []int{1, 2}, nil},
		{"Fallout - 2 serie 1080p", KindSeasonPack, "Fallout", []int{2}, nil},
		{"Invincible 4 serie CZ 1080p", KindSeasonPack, "Invincible", []int{4}, nil},
		{"Ulice 3 rada CZ", KindSeasonPack, "Ulice", []int{3}, nil},
		{"Fallout 1., 2. a 3. série", KindMultiSeason, "Fallout", []int{1, 2, 3}, nil},
		{"Fallout 1. a 3. série", KindMultiSeason, "Fallout", []int{1, 3}, nil},
		{"Fallout 2. série 1.-8. díl", KindMultiEpisode, "Fallout", []int{2}, []int{1, 2, 3, 4, 5, 6, 7, 8}},
	}
	for _, c := range cases {
		for _, show := range []bool{true, false} {
			p := Parse(c.name, Hints{Show: show})
			if p.Kind.Value != c.kind || p.Show == nil || !slices.Equal(p.Show.Seasons, c.seasons) || !slices.Equal(p.Show.Episodes, c.episodes) {
				t.Errorf("%q (show %v): want %s %v %v, got %s %+v", c.name, show, c.kind, c.seasons, c.episodes, p.Kind.Value, p.Show)
				continue
			}
			if CleanName(p.Title.Value) != CleanName(c.title) {
				t.Errorf("%q: want title %q, got %q", c.name, c.title, p.Title.Value)
			}
		}
	}
	// Italian football and a bare Serie are no season.
	for _, n := range []string{"Calcio 5 Serie A 1080p", "Calcio 5 Serie B 1080p", "La Casa de Papel Serie 1080p", "World War II Serie", "Rocky II Rada", "Terminator 2 Serie 1080p", "Mr Robot 4 serie 2019 720p"} {
		if p := Parse(n, Hints{Show: true}); p.Show != nil && len(p.Show.Seasons) > 0 {
			t.Errorf("%q: wrongly read season %v", n, p.Show.Seasons)
		}
	}
}
