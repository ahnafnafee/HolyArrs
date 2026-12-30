package mediafiles

import "testing"

// The old apps' title words give the names those apps gave, so a Library that
// came from them is not renamed for a "&" or an accent.
func TestCleanNamesMatchTheOldApps(t *testing.T) {
	for _, c := range []struct {
		title                          string
		year                           int
		clean, cleanYear, cleanWithout string
	}{
		{"The Abandons", 2025, "The Abandons", "The Abandons 2025", "The Abandons"},
		{"The Office (US)", 2005, "The Office US", "The Office US 2005", "The Office US"},
		{"The Office (2005)", 2005, "The Office 2005", "The Office 2005", "The Office"},
		{"The Office (2005)", 2006, "The Office 2005", "The Office 2005", "The Office"},
		{"The Office", 0, "The Office", "The Office", "The Office"},
		{"Marvel's The Show: Part", 2025, "Marvels The Show Part", "Marvels The Show Part 2025", "Marvels The Show Part"},
		{"(500) Days", 2009, "500 Days", "500 Days 2009", "500 Days"},
		{"Les Revenants", 2012, "Les Revenants", "Les Revenants 2012", "Les Revenants"},
		{"The Office (US", 2005, "The Office US", "The Office US 2005", "The Office US"},
		{"Law & Order", 1990, "Law and Order", "Law and Order 1990", "Law and Order"},
		{"Pokémon", 1997, "Pokemon", "Pokemon 1997", "Pokemon"},
		{"İstanbullu Gelin", 2017, "Istanbullu Gelin", "Istanbullu Gelin 2017", "Istanbullu Gelin"},
		{"Έτερος Εγώ", 2016, "Ετερος Εγω", "Ετερος Εγω 2016", "Ετερος Εγω"},
		{"The Title's", 2016, "The Title's", "The Titles 2016", "The Title's"},
		{"Love, Death + Robots", 2019, "Love Death + Robots", "Love Death + Robots 2019", "Love Death + Robots"},
		{"Face/Off", 1997, "Face Off", "Face Off 1997", "Face Off"},
		{"Show - Part", 2020, "Show Part", "Show Part 2020", "Show Part"},
		{"M.A.S.H. Spider-Man!", 1972, "M.A.S.H. Spider-Man!", "M.A.S.H. Spider-Man! 1972", "M.A.S.H. Spider-Man!"},
		{"進撃の巨人 ガンダム", 2013, "進撃の巨人 ガンダム", "進撃の巨人 ガンダム 2013", "進撃の巨人 ガンダム"},
		{"Чёрный йод", 2020, "Чёрный йод", "Чёрный йод 2020", "Чёрный йод"},
	} {
		for pat, want := range map[string]string{"{Series CleanTitle}": c.clean, "{Series CleanTitleYear}": c.cleanYear, "{Series CleanTitleWithoutYear}": c.cleanWithout} {
			if got := Folder(NamingSettings{FolderPattern: pat}, NameFacts{Title: c.title, Year: c.year}); got != want {
				t.Errorf("%s of %q (%d) = %q, want %q", pat, c.title, c.year, got, want)
			}
		}
	}
}

func TestOldTitleWordsAndYears(t *testing.T) {
	for _, c := range []struct{ pat, title, want string }{
		{"{Series TitleWithoutYear}", "The Office (2005)", "The Office"},
		{"{Series TitleWithoutYear} {(Series Year)}", "The Office (2005)", "The Office (2005)"},
		{"{Series CleanTitleWithoutYear} {(Series Year)}", "The Office (US)", "The Office US (2005)"},
		{"{Movie CleanTitle} ({Release Year})", "The Office (2005)", "The Office 2005"}, // Radarr writes the year twice here
		{"{Movie CleanTitle} ({Release Year})", "Law & Order", "Law and Order (2005)"},
		{"{title}", "Law & Order (US)", "Law & Order (US)"},
	} {
		if got := Folder(NamingSettings{FolderPattern: c.pat}, NameFacts{Title: c.title, Year: 2005}); got != c.want {
			t.Errorf("%s of %q = %q, want %q", c.pat, c.title, got, c.want)
		}
	}
}

// A season folder is looked up by its name, so the show name in it must stay
// as it was, or new episodes would start a second folder.
func TestSeasonFolderKeepsItsShowName(t *testing.T) {
	for _, c := range []struct{ word, title, want string }{
		{"{Series CleanTitle}", "Law & Order: Special Victims Unit", "Law & Order Special Victims Unit Season 01"},
		{"{Series TitleWithoutYear}", "The Office (2005)", "The Office (2005) Season 01"},
		{"{Series CleanTitleWithoutYear}", "The Office (2005)", "The Office (2005) Season 01"},
		{"{Series CleanTitleYear}", "The Office (2005)", "The Office (2005) 2005 Season 01"},
		{"{Series CleanTitleYear} {(Series Year)}", "The Office", "The Office 2005 (2005) Season 01"},
	} {
		s := NamingDefaults()
		s.SeasonFolderPattern = c.word + " Season {season:00}"
		if got := SeasonFolder(s, NameFacts{Title: c.title, Year: 2005}, 1); got != c.want {
			t.Errorf("%s: got %q, want %q", c.word, got, c.want)
		}
	}
}

// Music keeps its own Clean rules.
func TestMusicCleanNameUnchanged(t *testing.T) {
	if got, want := tokValue(parseTok("Artist CleanName"), map[string]string{"artist": "Earth, Wind & Fire: Live"}), "Earth, Wind & Fire Live"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
