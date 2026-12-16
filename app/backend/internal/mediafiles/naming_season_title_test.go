package mediafiles

import (
	"strings"
	"testing"
)

// #1320: the season folder pattern takes the show's own words.
func TestSeasonFolderShowWords(t *testing.T) {
	show := NameFacts{Title: "The Office", Year: 2005, TVDB: "73244", Step: "1080p_web", Group: "HOLYARRS"}
	for pat, want := range map[string]string{
		"Season {season}":                        "Season 1",
		"{title} Season {season_padded}":         "The Office Season 01",
		"{sort_title} ({year}) S{season_padded}": "Office, The (2005) S01",
		"{Series Title} - Season {season}":       "The Office - Season 1",
		"Season {season} {tvdb-{tvdb}}":          "Season 1 {tvdb-73244}",
		"Season {season} {quality} {group}":      "Season 1",
	} {
		s := NamingDefaults()
		s.SeasonFolderPattern = pat
		if got := SeasonFolder(s, show, 1); got != want {
			t.Errorf("%q = %q, want %q", pat, got, want)
		}
	}
	s := NamingDefaults()
	s.SeasonFolderPattern = "{title} Season {season_padded}"
	if got := SeasonFolder(s, NameFacts{Title: strings.Repeat("Long ", 60)}, 2); len(got) > MaxComponent || !strings.HasSuffix(got, " Season 02") {
		t.Errorf("long name = %q", got)
	}
	if got := SeasonFolder(s, show, 0); got != DefaultSpecialsFolder {
		t.Errorf("specials = %q", got)
	}
	if got := EpisodePath(s, "The Office", EpisodeFacts{NameFacts: show, Season: 1, Episodes: []int{1}}); !strings.HasPrefix(got, "The Office/The Office Season 01/") {
		t.Errorf("path = %q", got)
	}
}
