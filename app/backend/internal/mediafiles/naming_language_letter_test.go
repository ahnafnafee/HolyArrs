package mediafiles

import "testing"

// The letter folder follows the naming language, so a movie or show named
// in French files under its French first letter (#1483).
func TestNamingLanguageLetterFolder(t *testing.T) {
	old := TitleNamer
	t.Cleanup(func() { TitleNamer = old })
	TitleNamer = func(kind, tmdbID, lang string) string {
		if lang == "fr" && tmdbID == "1" {
			return map[string]string{"movie": "L'Homme à la hotte", "show": "Le Bureau des légendes"}[kind]
		}
		return ""
	}
	s := NamingDefaults()
	s.TitleLanguage = "fr"
	s.GroupByLetter, s.ShowGroupByLetter = true, true
	if got := MovieFolder(s, NameFacts{Title: "The Man with the Bag", Year: 2025, TMDB: "1"}); got != "H/L'Homme à la hotte (2025)" {
		t.Fatalf("movie folder = %q", got)
	}
	if got := ShowFolderIn(s, NameFacts{Title: "The Bureau", Year: 2015, TMDB: "1"}); got != "B/Le Bureau des légendes (2015)" {
		t.Fatalf("show folder = %q", got)
	}
	if got := MovieGroupFolderFor(s, NameFacts{Title: "The Man with the Bag", TMDB: "1"}); got != "H" {
		t.Fatalf("rename letter = %q", got)
	}
	s.FolderPattern = "{title_first} - {sort_title} ({year})"
	s.GroupByLetter = false
	if got := Folder(s, NameFacts{Title: "The Man with the Bag", Year: 2025, TMDB: "1"}); got != "H - Homme à la hotte, L' (2025)" {
		t.Fatalf("token folder = %q", got)
	}
	// No kept French name: the English title keeps the English rule.
	if got := Folder(s, NameFacts{Title: "The Matrix", Year: 1999, TMDB: "2"}); got != "M - Matrix, The (1999)" {
		t.Fatalf("untranslated = %q", got)
	}
}

// A title in a language skips that language's leading article, and only
// that language's: English rules never touch a translated name.
func TestSortTitleArticles(t *testing.T) {
	for _, c := range []struct{ title, lang, sort, first string }{
		{"The Matrix", "", "Matrix, The", "M"},
		{"A Quiet Place", "", "Quiet Place, A", "Q"},
		{"An Education", "en", "Education, An", "E"},
		{"L'Homme à la hotte", "fr", "Homme à la hotte, L'", "H"},
		{"L’Odyssée", "fr", "Odyssée, L’", "O"},
		{"Les Misérables", "fr", "Misérables, Les", "M"},
		{"Le Roi lion", "fr", "Roi lion, Le", "R"},
		{"La La Land", "fr", "La Land, La", "L"},
		{"A bout de souffle", "fr", "A bout de souffle", "A"},
		{"Un homme et une femme", "fr", "Un homme et une femme", "U"},
		{"Der Untergang", "de", "Untergang, Der", "U"},
		{"Das Boot", "de", "Boot, Das", "B"},
		{"El laberinto del fauno", "es", "laberinto del fauno, El", "L"},
		{"Los Otros", "es", "Otros, Los", "O"},
		{"Il Padrino", "it", "Padrino, Il", "P"},
		{"I Care a Lot", "it", "I Care a Lot", "I"},
		{"L'ultimo bacio", "it", "ultimo bacio, L'", "U"},
		{"O Auto da Compadecida", "pt", "Auto da Compadecida, O", "A"},
		{"De Lift", "nl", "Lift, De", "L"},
		{"O Auto da Compadecida", "pt-br", "Auto da Compadecida, O", "A"},
		{"A Pál utcai fiúk", "hu", "Pál utcai fiúk, A", "P"},
		{"Els Pastorets", "ca", "Pastorets, Els", "P"},
		{"The Dark Knight : Le Chevalier noir", "fr", "Dark Knight : Le Chevalier noir, The", "D"},
		{"Le", "fr", "Le", "L"},
		{"L'", "fr", "L'", "L"},
		{"Lesbian Vampire Killers", "fr", "Lesbian Vampire Killers", "L"},
		{"Le Mans 66", "ja", "Le Mans 66", "L"},
	} {
		if got := sortTitleIn(c.title, c.lang); got != c.sort {
			t.Errorf("sortTitleIn(%q, %q) = %q, want %q", c.title, c.lang, got, c.sort)
		}
		if got := titleFirstIn(c.title, c.lang); got != c.first {
			t.Errorf("titleFirstIn(%q, %q) = %q, want %q", c.title, c.lang, got, c.first)
		}
	}
}
