package releasename

import (
	"slices"
	"testing"
)

// Norwegian and Danish releases spell æ, ø and å as ae, oe and aa, or drop the marks.
func TestNameForms_NordicLetters(t *testing.T) {
	for _, c := range []struct{ name, release string }{
		{"Trollet på Blåbærøya", "Trollet Paa Blaabaeroeya"}, // æ, ø and å in one name
		{"Trollet på Blåbærøya", "Trollet Pa Blabaeroya"},
		{"TROLLET PÅ BLÅBÆRØYA", "Trollet Paa Blaabaeroeya"},
		{"Den røde færge", "Den Roede Faerge"},
		{"Ærlige Åse og Øyvind", "Aerlige Aase Og Oeyvind"},
	} {
		if f := NameForms(c.name); !slices.Contains(f, CleanName(c.release)) {
			t.Errorf("%q: forms %q miss %q", c.name, f, CleanName(c.release))
		}
	}
}
