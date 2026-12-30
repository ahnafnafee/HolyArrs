package mediafiles

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Sonarr's {Series TitleTheYear}: the article moves behind the name and the
// year follows it, once.
func TestSortTitleYearWord(t *testing.T) {
	for _, c := range []struct {
		pat, title string
		year       int
		want       string
	}{
		{"{Series TitleTheYear} - Season {season:0}", "The Abandons", 2025, "Abandons, The (2025) - Season 1"},
		{"{sort_title_year} - Season {season}", "The Abandons", 2025, "Abandons, The (2025) - Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "Copper Valley", 2025, "Copper Valley (2025) - Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "The Office (2005)", 2005, "Office, The (2005) - Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "The Abandons", 0, "Abandons, The - Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "The Office (US)", 2005, "Office, The (US) (2005) - Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "The Office (2005)", 2006, "Office, The (2005) - Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "The Office (2005)", 0, "Office, The (2005) - Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "(500) Days", 2009, "(500) Days (2009) - Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "", 0, "Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "A Show", 2020, "Show, A (2020) - Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "An Idiot Abroad", 2010, "Idiot Abroad, An (2010) - Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "Les Revenants", 2012, "Les Revenants (2012) - Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "The Office (US", 2005, "Office (US, The (2005) - Season 1"},
		{"{Series TitleTheYear} - Season {season:0}", "The Show [US]", 2025, "Show [US], The (2025) - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "The Office (US", 2005, "Office US, The 2005 - Season 1"},
		{"{Series TitleTheYear} ({Series Year}) - Season {season:0}", "The Abandons", 2025, "Abandons, The (2025) - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "The Abandons", 2025, "Abandons, The 2025 - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "The Abandons", 0, "Abandons, The - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "The Office (US)", 2005, "Office, The US 2005 - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "The Office (2005)", 2006, "Office, The 2005 - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "(500) Days", 2009, "500 Days 2009 - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "Marvel's The Show: Part", 2025, "Marvels The Show Part 2025 - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "Law & Order", 1990, "Law and Order 1990 - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "Love, Death & Robots", 2019, "Love Death and Robots 2019 - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "The Good, the Bad", 2005, "Good the Bad, The 2005 - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "Pokémon", 1997, "Pokemon 1997 - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "がんばれ", 2005, "がんばれ 2005 - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "The Title's", 2016, "Title's, The 2016 - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "One - Two/Three", 2016, "One Two Three 2016 - Season 1"},
		{"{Series CleanTitleTheYear} - Season {season:0}", "", 0, "Season 1"},
		{"{Series.TitleTheYear}.S{season:00}", "The Abandons", 2025, "Abandons,.The.(2025).S01"},
	} {
		s := NamingDefaults()
		s.SeasonFolders, s.SeasonFolderPattern = true, c.pat
		if err := s.Validate(); err != nil {
			t.Errorf("%s: %v", c.pat, err)
			continue
		}
		if got := SeasonFolder(s, NameFacts{Title: c.title, Year: c.year}, 1); got != c.want {
			t.Errorf("%s with %s (%d):\n got  %q\n want %q", c.pat, c.title, c.year, got, c.want)
		}
	}
}

// Only the name of a long title is cut: the year and the season number stay
// whole.
func TestSortTitleYearLongTitle(t *testing.T) {
	for w, year := range map[string]string{"{Series TitleTheYear}": " (2025)", "{Series CleanTitleTheYear}": " 2025"} {
		s := NamingDefaults()
		s.SeasonFolders, s.SeasonFolderPattern = true, w+" - Season {season:0}"
		for _, letter := range []string{"x", "é", "転"} {
			for n := 40; n < 260; n++ {
				got := SeasonFolder(s, NameFacts{Title: "The " + strings.Repeat(letter, n), Year: 2025}, 3)
				first := letter
				if letter == "é" && strings.Contains(w, "Clean") {
					first = "e"
				}
				if len(got) > MaxComponent || !utf8.ValidString(got) || !strings.HasPrefix(got, first) || !strings.HasSuffix(got, year+" - Season 3") {
					t.Fatalf("%s, %d letters: %q", w, n, got)
				}
			}
		}
	}
}

// The word names a show on its own, so a show folder pattern may hold only it.
func TestSortTitleYearShowFolder(t *testing.T) {
	s := NamingDefaults()
	s.ShowFolderPattern = "{Series TitleTheYear}"
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := ShowFolder(s, NameFacts{Title: "The Abandons", Year: 2025}); got != "Abandons, The (2025)" {
		t.Fatalf("got %q", got)
	}
}

// A long name never takes the season number away, or every season of the
// show would share one folder.
func TestLongCleanTitleYearKeepsSeason(t *testing.T) {
	s := NamingDefaults()
	s.SeasonFolders, s.SeasonFolderPattern = true, "{Series CleanTitleYear} - Season {season:0}"
	for _, n := range []int{20, 184, 190, 260} {
		if got := SeasonFolder(s, NameFacts{Title: strings.Repeat("x", n), Year: 2025}, 3); len(got) > MaxComponent || !strings.HasSuffix(got, " 2025 - Season 3") {
			t.Errorf("%d letters: %q", n, got)
		}
	}
}
