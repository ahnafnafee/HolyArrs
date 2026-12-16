package mediafiles

import (
	"slices"
	"strings"
	"unicode"
)

// MaxSearchWords caps the extra search words saved on a Title; each is one
// more request to every Source a search asks.
const MaxSearchWords = 3

// CleanSearchWords trims typed search words and says whether they can be
// sent: at least 3 letters or digits and at most 120 characters, the same
// limits a Title's other names have.
func CleanSearchWords(s string) (string, bool) {
	s = strings.Join(strings.Fields(s), " ")
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return s, n >= 3 && len([]rune(s)) <= 120
}

// CleanSearchWordsList cleans the words saved on a Title, leaving out empty
// entries and repeats; ok is false when one can't be sent or there are too
// many.
func CleanSearchWordsList(in []string) (out []string, ok bool) {
	out = []string{}
	for _, s := range in {
		if strings.TrimSpace(s) == "" {
			continue
		}
		w, ok := CleanSearchWords(s)
		if !ok {
			return nil, false
		}
		if !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, w) }) {
			out = append(out, w)
		}
	}
	return out, len(out) <= MaxSearchWords
}

// KeepSearchWords makes sure every saved search word is one of the Title's
// other names, so releases and files under it are matched to the Title. Call
// it with Aliases holding only the metadata source's names (ProviderAliases):
// it notes in SearchAdded the words it had to add.
func (t *Title) KeepSearchWords() {
	t.SearchAdded = []string{}
	for _, w := range t.SearchWords {
		if !slices.ContainsFunc(t.Aliases, func(a string) bool { return strings.EqualFold(a, w) }) {
			t.Aliases = append(t.Aliases, w)
			t.SearchAdded = append(t.SearchAdded, w)
		}
	}
}

// ProviderAliases are the Title's other names without the search words
// KeepSearchWords added, so a name the metadata source also lists stays.
func (t *Title) ProviderAliases() []string {
	return slices.DeleteFunc(slices.Clone(t.Aliases), func(a string) bool {
		return slices.ContainsFunc(t.SearchAdded, func(w string) bool { return strings.EqualFold(a, w) })
	})
}

// SetSearchWords replaces the saved search words; the ones taken away stop
// being other names of the Title unless the metadata source lists them too.
func (t *Title) SetSearchWords(words []string) {
	t.Aliases = t.ProviderAliases()
	t.SearchWords = words
	t.KeepSearchWords()
}
