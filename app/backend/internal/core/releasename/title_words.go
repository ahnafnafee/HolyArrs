package releasename

import (
	"strconv"
	"strings"
)

// titleWordTags are tag words that are also everyday title words ("The
// Cam", "A Complete Unknown", "Dual"). One of them stays in the title when
// the next word is a year or a plain word, as the old apps read it.
var titleWordTags = setOf("cam", "ts", "complete", "web", "dvd", "dual", "real", "extras", "trailer", "sample",
	"password", "internal", "proper", "dubbed")

func titleTag(toks []string, i int) bool {
	if !titleWordTags[strings.ToLower(toks[i])] || i+1 >= len(toks) {
		return false
	}
	next := strings.ToLower(toks[i+1])
	return reYear.MatchString(next) && i+2 < len(toks) || plainWord(next) && !reNumber(next)
}

// plainWord says a lower-case word is neither a tag, a language nor a
// number, so it reads as part of a title or a note.
func plainWord(t string) bool {
	_, lang := moreLangWords[t]
	return !lang && !isTag(t) && !reNumber(t) && t != "dub" && t != "audio"
}

// langInTitle says the language word at toks[i] is a word of the title, as
// in "The.Italian.Job.2003" or "The.German.Doctor.2013": plain words follow
// it up to a year that is not the last word. The old apps end a movie title
// at its year, so such a word is never read as the language. A language
// right before the year ("Title.German.2011") or before other tags stays a
// language.
func langInTitle(toks []string, i int) bool {
	if !isLangWord(toks[i]) {
		return false
	}
	for j := i + 1; j < len(toks); j++ {
		t := strings.ToLower(toks[j])
		if reYear.MatchString(t) {
			y, _ := strconv.Atoi(t)
			return j > i+1 && y <= nextYear
		}
		if !plainWord(t) || langPair[t] || subTag(t) {
			return false
		}
	}
	return false
}
