package library

import (
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxAliases is a safety cap on the other names kept on one Title; Radarr has
// none. Matching runs in memory, so a few hundred names cost little.
const maxAliases = 200

// genericNames are common words that cannot tell one Title from another.
var genericNames = map[string]bool{
	"movie": true, "movies": true, "film": true, "films": true, "show": true, "series": true,
	"untitled": true, "the movie": true, "the film": true, "the series": true,
}

// usableAlias says whether a clean name is safe to match a release against:
// not a number, not a generic word, and not one short word.
func usableAlias(clean string) bool {
	if clean == "" || genericNames[clean] {
		return false
	}
	digits := true
	for _, c := range clean {
		if c < '0' || c > '9' {
			digits = false
			break
		}
	}
	if digits {
		return false
	}
	if strings.Contains(clean, " ") {
		return true
	}
	// One word: five Latin letters, or fewer in scripts where a word carries
	// more ("Тьма", "寄生虫"); a lone letter never.
	n := utf8.RuneCountInString(clean)
	for _, c := range clean {
		switch {
		case unicode.In(c, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			return n >= 2
		case unicode.IsLetter(c) && !unicode.Is(unicode.Latin, c):
			return n >= 3
		}
	}
	return n >= 5
}

// MergeAliases puts the fresh names first, then keeps the names a Title already
// has, skipping repeats (same clean name) and the Title's own name, up to
// maxAliases. Fresh first means a refresh rebuilds a list an older version
// filled with the wrong names, instead of freezing it.
func MergeAliases(have []string, name string, more []string) []string {
	out := make([]string, 0, len(have)+len(more))
	seen := map[string]bool{releasename.CleanName(name): true}
	add := func(list []string, filter bool) {
		for _, a := range list {
			a = strings.TrimSpace(a)
			c := releasename.CleanName(a)
			if c == "" || seen[c] || len(out) >= maxAliases || (filter && !usableAlias(c)) {
				continue
			}
			seen[c] = true
			out = append(out, a)
		}
	}
	add(more, true)
	add(have, false)
	return out
}
