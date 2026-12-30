package mediafiles

import (
	"iter"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// MaxSeasonNameWords is the longest season name found in a Release name.
const MaxSeasonNameWords = 6

// SeasonWord is a name a person says Releases give a season. First is the
// number the season's first episode has after it, when that is not 1: an arc
// may run on from the season before.
type SeasonWord struct {
	Name  string `json:"name"`
	First int    `json:"first,omitempty"`
}

// NameSeasons gives the show its seasons' names from its parts: the details
// source's own ones without the show's name in front, and the other names a
// person added.
func (t *TitleRef) NameSeasons(parts []Part) {
	t.SeasonNames, t.SeasonWords = SeasonNamesOf(parts), nil
	if len(t.SeasonNames) > 0 {
		names := append([]string{t.Name}, t.Aliases...)
		for n, name := range t.SeasonNames {
			t.SeasonNames[n] = OwnSeasonName(name, names)
		}
	}
	for _, p := range parts {
		if p.Kind != "season" || p.Number == nil || *p.Number <= 0 || len(p.OtherNames) == 0 {
			continue
		}
		if t.SeasonWords == nil {
			t.SeasonWords = map[int][]SeasonWord{}
		}
		t.SeasonWords[*p.Number] = p.OtherNames
	}
}

func (t *TitleRef) hasSeasonNames() bool { return len(t.SeasonNames)+len(t.SeasonWords) > 0 }

// HasSeasonNames says a season of the show can be given by its name.
func (t TitleRef) HasSeasonNames() bool { return t.hasSeasonNames() }

// seasonAndWord is a name of a season; typed says a person gave it.
type seasonAndWord struct {
	SeasonWord
	season int
	typed  bool
}

// namesOfSeasons goes through every name of every season.
func (t *TitleRef) namesOfSeasons() iter.Seq[seasonAndWord] {
	return func(yield func(seasonAndWord) bool) {
		for n, name := range t.SeasonNames {
			if !yield(seasonAndWord{SeasonWord{Name: name}, n, false}) {
				return
			}
		}
		for n, words := range t.SeasonWords {
			for _, w := range words {
				if !yield(seasonAndWord{w, n, true}) {
					return
				}
			}
		}
	}
}

// OwnSeasonName is a season's name without the show's name in front of it:
// "Tethe'alla" for "Tales of Symphonia The Animation: Tethe'alla", as
// Releases put the show's name first themselves. The longest of the show's
// names counts. What is left must be a name of its own, not a number, a
// Roman numeral or a few letters; otherwise the name stays as it is.
func OwnSeasonName(name string, showNames []string) string {
	name = strings.TrimSpace(name)
	spans := nameWords.FindAllStringIndex(name, -1)
	for k := len(spans) - 1; k > 0; k-- {
		rest := name[spans[k][0]:]
		if !standsAlone(rest) || inWord.MatchString(name[:spans[k][0]]) {
			continue
		}
		front := releasename.CleanName(name[:spans[k][0]])
		if slices.ContainsFunc(showNames, func(s string) bool { return front != "" && slices.Contains(releasename.NameForms(s), front) }) {
			return rest
		}
	}
	return name
}

// inWord is a name cut after the apostrophe of one word: "Dragon'|s Rising".
var inWord = regexp.MustCompile("\\p{L}['’`]$")

func standsAlone(name string) bool {
	letters := 0
	for _, r := range name {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return letters >= 4 && RealSeasonName(name) && strings.Trim(strings.ToUpper(name), "IVX ") != ""
}

// maxFirst is the highest number read after a season's name.
const maxFirst = 999

// CleanSeasonWords cleans the other names a person gives season number of a
// show, without the show's name in front. ok is false when there are too
// many, one can't be found in a Release name, or one says something else
// already: a number, the show itself or another season. Another season may
// have the name when the later one of the two starts at a later number.
func CleanSeasonWords(in []SeasonWord, number int, show TitleRef, parts []Part) (out []SeasonWord, ok bool) {
	if number <= 0 {
		return nil, false
	}
	names := append([]string{show.Name}, show.Aliases...)
	show.NameSeasons(parts)
	out = []SeasonWord{}
	for _, w := range in {
		cleaned, ok := CleanSearchWordsList([]string{w.Name})
		if !ok || w.First < 0 || w.First > maxFirst {
			return nil, false
		}
		if len(cleaned) == 0 {
			continue
		}
		name, first := OwnSeasonName(cleaned[0], names), max(w.First, 1)
		c := releasename.CleanName(name)
		if !RealSeasonName(name) || strings.IndexFunc(name, unicode.IsLetter) < 0 || len(nameWords.FindAllString(name, -1)) > MaxSeasonNameWords || nameMatch(&show, c) {
			return nil, false
		}
		for o := range show.namesOfSeasons() {
			if !o.typed && slices.ContainsFunc(show.SeasonWords[o.season], func(w SeasonWord) bool { return sameSeasonName(w.Name, o.Name) }) {
				continue // the person said at which number it starts there
			}
			if from := max(o.First, 1); o.season != number && sameSeasonName(o.Name, name) && (from == first || (o.season < number) != (from < first)) {
				return nil, false
			}
		}
		if first == 1 {
			first = 0
		}
		if i := slices.IndexFunc(out, func(o SeasonWord) bool { return sameSeasonName(o.Name, name) }); i >= 0 {
			if out[i].First != first {
				return nil, false
			}
			continue
		}
		out = append(out, SeasonWord{name, first})
	}
	return out, len(out) <= MaxSearchWords
}

// sameSeasonName says releases write two names alike.
func sameSeasonName(a, b string) bool {
	return slices.ContainsFunc(releasename.NameForms(a), func(f string) bool { return slices.Contains(releasename.NameForms(b), f) })
}
