package mediafiles

import "testing"

func TestNamingAvoidsDoubledYearSuffix(t *testing.T) {
	s := NamingDefaults()
	s.EpisodePattern = "{title} ({year}) - {episode} - {episode_title}"

	dw := NameFacts{Title: "Doctor Who (2005)", Year: 2005, Ext: ".mkv"}
	ep := EpisodeFacts{NameFacts: dw, Season: 1, Episodes: []int{1}, Titles: []string{"Rose"}}
	if got := ShowFolder(s, dw); got != "Doctor Who (2005)" {
		t.Fatalf("ShowFolder = %q, want %q", got, "Doctor Who (2005)")
	}
	if got := EpisodeFile(s, ep); got != "Doctor Who (2005) - S01E01 - Rose.mkv" {
		t.Fatalf("EpisodeFile = %q, want %q", got, "Doctor Who (2005) - S01E01 - Rose.mkv")
	}
	if got := Folder(NamingSettings{FolderPattern: "{title_year}"}, dw); got != "Doctor Who (2005)" {
		t.Fatalf("title_year = %q, want %q", got, "Doctor Who (2005)")
	}
	if got := Folder(NamingSettings{FolderPattern: "{year} - {title}"}, dw); got != "2005 - Doctor Who (2005)" {
		t.Fatalf("separate year = %q, want %q", got, "2005 - Doctor Who (2005)")
	}
	if got := Folder(NamingSettings{FolderPattern: "{title} {(year)}"}, dw); got != "Doctor Who (2005)" {
		t.Fatalf("wrapped year = %q, want %q", got, "Doctor Who (2005)")
	}
	if got := Folder(NamingSettings{FolderPattern: "{title:10} ({year})"}, dw); got != "Doctor Who (2005)" {
		t.Fatalf("truncated title keeps year = %q, want %q", got, "Doctor Who (2005)")
	}

	// Non-year disambiguation keeps the year, and a different year is still added.
	office := NameFacts{Title: "The Office (US)", Year: 2005}
	if got := ShowFolder(s, office); got != "The Office (US) (2005)" {
		t.Fatalf("The Office (US) = %q, want %q", got, "The Office (US) (2005)")
	}
	otherYear := NameFacts{Title: "Some Show (2005)", Year: 2020}
	if got := ShowFolder(s, otherYear); got != "Some Show (2005) (2020)" {
		t.Fatalf("different year = %q, want %q", got, "Some Show (2005) (2020)")
	}
}
