package mediafiles

import "testing"

// A naming language puts the title's translated name in new folder and
// file names; without one (or without a kept translation) the stored name stays.
func TestNamingLanguage(t *testing.T) {
	old := TitleNamer
	t.Cleanup(func() { TitleNamer = old })
	TitleNamer = func(kind, tmdbID, lang string) string {
		if lang == "de" && tmdbID == "1" {
			return map[string]string{"movie": "Das Boot", "show": "Dunkel"}[kind]
		}
		return ""
	}
	f := NameFacts{Title: "The Boat", Year: 1981, TMDB: "1", Step: "1080p_bluray", Ext: ".mkv"}
	s := NamingDefaults()
	if got := Folder(s, f); got != "The Boat (1981)" {
		t.Fatalf("default folder = %q", got)
	}
	s.TitleLanguage = "de"
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := Folder(s, f); got != "Das Boot (1981)" {
		t.Fatalf("folder = %q", got)
	}
	if got := FileName(s, f); got != "Das Boot (1981) 1080p BluRay.mkv" {
		t.Fatalf("file = %q", got)
	}
	if got := ShowFolder(s, NameFacts{Title: "Dark", Year: 2017, TMDB: "1"}); got != "Dunkel (2017)" {
		t.Fatalf("show folder = %q", got)
	}
	if got := Folder(s, NameFacts{Title: "Other", Year: 2000, TMDB: "2"}); got != "Other (2000)" {
		t.Fatalf("no translation = %q", got)
	}
	s.TitleLanguage = "xx"
	if s.Validate() == nil {
		t.Fatal("odd language accepted")
	}
}

// Episode names follow the naming language too, in aired order only.
func TestNamingLanguageEpisodes(t *testing.T) {
	old := EpisodeNamer
	t.Cleanup(func() { EpisodeNamer = old })
	EpisodeNamer = func(tmdbID string, season int, lang string) map[int]string {
		if lang == "de" && tmdbID == "1" && season == 1 {
			return map[int]string{1: "Wie oben, so unten", 2: "Inmitten von Visionen"}
		}
		return nil
	}
	base := EpisodeFacts{NameFacts: NameFacts{Title: "Show", TMDB: "1", Ext: ".mkv"}, Order: OrderAired, Season: 1, Episodes: []int{1}, Titles: []string{"As Above"}}
	de := NamingDefaults()
	de.TitleLanguage = "de"
	multi := base
	multi.Episodes, multi.Titles = []int{1, 3}, []string{"As Above", "Murmuration"}
	other := base
	other.TMDB = "2"
	season2 := base
	season2.Season = 2
	abs := base
	abs.Order = OrderAbsolute
	for _, c := range []struct {
		name string
		s    NamingSettings
		f    EpisodeFacts
		want string
	}{
		{"no language keeps the name", NamingDefaults(), base, "Show - S01E01 - As Above.mkv"},
		{"german", de, base, "Show - S01E01 - Wie oben, so unten.mkv"},
		{"multi keeps the name it has no translation for", de, multi, "Show - S01E01-E03 - Wie oben, so unten + Murmuration.mkv"},
		{"no translation kept", de, other, "Show - S01E01 - As Above.mkv"},
		{"season without one", de, season2, "Show - S02E01 - As Above.mkv"},
		{"absolute order is not asked", de, abs, "Show - S01E01 - As Above.mkv"},
	} {
		if got := EpisodeFile(c.s, c.f); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
