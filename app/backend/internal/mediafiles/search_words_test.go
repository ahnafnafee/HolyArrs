package mediafiles

import (
	"slices"
	"testing"
)

// A saved word that is also the metadata source's name must stay a name of
// the Title when the owner removes it (#1978, reported on #2096).
func TestSetSearchWords_KeepsProviderNames(t *testing.T) {
	ti := Title{Aliases: []string{"Murder on Trial"}}
	ti.SetSearchWords([]string{"murder on trial", "Own Words"})
	if !slices.Equal(ti.Aliases, []string{"Murder on Trial", "Own Words"}) || !slices.Equal(ti.SearchAdded, []string{"Own Words"}) {
		t.Fatalf("saved: aliases %q added %q", ti.Aliases, ti.SearchAdded)
	}
	ti.SetSearchWords([]string{})
	if !slices.Equal(ti.Aliases, []string{"Murder on Trial"}) || len(ti.SearchAdded) != 0 {
		t.Fatalf("cleared: aliases %q added %q", ti.Aliases, ti.SearchAdded)
	}
	// Saved twice, then the metadata source starts listing the word: removing
	// it later keeps the source's name.
	ti.SetSearchWords([]string{"New Name"})
	ti.SetSearchWords([]string{"New Name"})
	if !slices.Equal(ti.Aliases, []string{"Murder on Trial", "New Name"}) {
		t.Fatalf("twice: aliases %q", ti.Aliases)
	}
	ti.Aliases = append(ti.ProviderAliases(), "New Name") // a refresh that lists it
	ti.KeepSearchWords()
	ti.SetSearchWords(nil)
	if !slices.Equal(ti.Aliases, []string{"Murder on Trial", "New Name"}) {
		t.Fatalf("after refresh: aliases %q", ti.Aliases)
	}
}
