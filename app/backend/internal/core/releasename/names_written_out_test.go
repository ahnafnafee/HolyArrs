package releasename

import (
	"slices"
	"testing"
)

// A name with its letters written out goes through every other rule too, and
// a name that mixes German and Nordic letters is written out as a whole.
func TestNameFormsWrittenOutWithOtherRules(t *testing.T) {
	for _, c := range []struct{ name, release string }{
		{"Ångström", "Aangstroem"},         // both kinds of letter
		{"Ångström", "Angstroem"},          // only the German one written out
		{"Ångström", "Aangstrom"},          // only the Nordic one
		{"Ångström", "Angstrom"},           // marks dropped
		{"Blåfjell 2", "Blaafjell II"},     // last number the other way
		{"Fjord & Våren", "Fjord Vaaren"},  // "&" dropped
		{"Ulven: The Røde", "Ulven Roede"}, // subtitle article dropped
		{"Åse's Hus", "Aases Hus"},         // apostrophe dropped
		{"Für Elise's Bruder", "Fuer Elises Bruder"},
		{"Grün III", "Gruen 3"},
	} {
		if f := NameForms(c.name); !slices.Contains(f, CleanName(c.release)) {
			t.Errorf("%q: forms %q miss %q", c.name, f, CleanName(c.release))
		}
	}
	for _, c := range []struct{ name, release string }{
		{"Før", "Fore"}, {"Boe", "Bø"}, {"Blåfjell 2", "Blaafjell III"}, {"Aas", "As"},
	} {
		if SameName(c.name, CleanName(c.release)) {
			t.Errorf("%q must not match %q", c.name, c.release)
		}
	}
	for _, n := range []string{"Arrival", "Pokémon", "", "Тьма", "寄生虫"} {
		if f := NameForms(n); len(f) != 1 {
			t.Errorf("%q has no letters to write out, forms %q", n, f)
		}
	}
}
