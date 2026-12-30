package migrate

import (
	"maps"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A Sonarr season folder that starts with {Series TitleTheYear} comes over.
func TestTranslatePatternTitleTheYear(t *testing.T) {
	got, why, ok := translatePattern("{Series TitleTheYear} - Season {season:0}", ourWords)
	if want := "{sort_title_year} - Season {season}"; !ok || got != want {
		t.Fatalf("got %q ok=%v (%s), want %q", got, ok, why, want)
	}
}

// A title word that names files here under their spelling is kept as they
// wrote it, so the folders keep their names.
func TestTranslatePatternKeepsTitleWords(t *testing.T) {
	for in, want := range map[string]string{
		"{Series CleanTitleTheYear} - Season {season:0}": "{Series CleanTitleTheYear} - Season {season}",
		"{Series.TitleTheYear}.S{season:00}":             "{Series.TitleTheYear}.S{season_padded}",
		"{Series CleanTitleWithoutYear} {(Series Year)}": "{Series CleanTitleWithoutYear} ({year})",
		"{Series CleanTitleYear}":                        "{Series CleanTitleYear}",
		"{Movie CleanTitleThe} ({Release Year})":         "{Movie CleanTitleThe} ({year})",
	} {
		if got, why, ok := translatePattern(in, ourWords); !ok || got != want {
			t.Errorf("%s: got %q ok=%v (%s), want %q", in, got, ok, why, want)
		}
	}
	for _, w := range []string{"{Series CleanTitleTheYear}", "{Series.CleanTitleYear}", "{Series CleanTitleWithoutYear} {(Series Year)}", "{series titletheyear}"} {
		in := w + " - S{season:00}E{episode:00}"
		got, why, ok := translatePattern(in, ourWords)
		if !ok {
			t.Errorf("%s refused: %s", in, why)
			continue
		}
		namesAlike(t, in, got, patEpisode)
	}
	// Music has no movie or show title, and a word nobody knows stays refused.
	for in, words := range map[string]map[string]bool{
		"{Series CleanTitleTheYear}":      musicOurWords,
		"{Series TitleSomething}":         ourWords,
		"{Series TitleFirstCharacter}":    ourWords,
		"{Series Title} {Custom Formats}": ourWords,
	} {
		if got, _, ok := translatePattern(in, words); ok {
			t.Errorf("%s: came over as %q", in, got)
		}
	}
}

// One pattern HolyArrs can't take is left out by itself; the other naming
// settings of that Sonarr still come over and fit together.
func TestNamingPlanLeavesOutOnlyWhatDoesNotFit(t *testing.T) {
	p := BuildPlan([]Input{{ID: 1, Snap: &Snapshot{Kind: Sonarr, Naming: map[string]any{
		"seriesFolderFormat":    "{Series CleanTitleWithoutYear} {(Series Year)}",
		"seasonFolderFormat":    "{Series TitleTheYear} - Season {season:0}",
		"specialsFolderFormat":  "{Series TitleTheYear} - Specials",
		"standardEpisodeFormat": "S{season:00}E{episode:00} - {Episode Title}",
		"dailyEpisodeFormat":    "{Series Title} - {Air-Date} - {Episode Title}",
	}}}}, Choices{})
	got := item(t, p, GroupNaming, "naming:sonarr").Naming
	want := map[string]string{
		"show_folder_pattern":   "{Series CleanTitleWithoutYear} {(Series Year)}", // a Clean word stays as written
		"season_folder_pattern": "{sort_title_year} - Season {season}",
		"daily_pattern":         "{title} - {air_date} - {episode_title}",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, k := range []string{"specialsFolderFormat", "standardEpisodeFormat"} {
		if _, ok := notMoved(p, "sonarr naming."+k); !ok {
			t.Errorf("%s is not listed as left out: %+v", k, p.NotMoved)
		}
	}
	s := mediafiles.NamingDefaults()
	for k, v := range got {
		setNaming(&s, k, v)
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if n := mediafiles.SeasonFolder(s, mediafiles.NameFacts{Title: "The Abandons", Year: 2025}, 1); n != "Abandons, The (2025) - Season 1" {
		t.Errorf("season folder %q", n)
	}
}
