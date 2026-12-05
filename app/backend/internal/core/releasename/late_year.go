package releasename

import (
	"slices"
	"strconv"
	"strings"
)

// yearAfterLanguage reads the year in "Title.German.2011.DL.1080p" or
// "Title.German.DL.2011": a year that follows only language words (and the
// dub words that pair with them) from the first tag on. It sets r.Year and
// gives toks without that year, so the tags read as before; the title still
// ends at the first tag. Any other toks come back unchanged.
func yearAfterLanguage(r *Result, toks []string, first, yearAt int) []string {
	if yearAt >= 0 {
		return toks // a year before the first tag wins
	}
	j := first
	for j < len(toks) && (isLangWord(strings.ToLower(toks[j])) || langPair[strings.ToLower(toks[j])]) {
		j++
	}
	if j == first || j == len(toks) || !reYear.MatchString(toks[j]) {
		return toks
	}
	y, _ := strconv.Atoi(toks[j])
	if y > nextYear {
		return toks
	}
	r.Year = sure(y)
	return slices.Delete(slices.Clone(toks), j, j+1)
}

// langPair are words that stand next to a language word in a name
// ("German.DL", "MULTi", "Dubbed") and say nothing else about the release.
var langPair = setOf("dl", "ml", "multi", "dual", "dubbed", "subbed", "vostfr", "truefrench")

func sure[T any](v T) Field[T] { return Field[T]{v, Sure} }

func likely[T any](v T) Field[T] { return Field[T]{v, Likely} }
