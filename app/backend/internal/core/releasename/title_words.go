package releasename

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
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

// reAfterTitle is the word a release name writes right after its title.
var reAfterTitle = regexp.MustCompile(`^(?:19|20)\d\d$|^s\d+(?:e\d+)*$`)

// SampleWord says a name holds one of titles that has the word "sample" in
// it ("Free Sample"), and whether the name has the word outside those titles
// too, as a clip of such a title does. A title with no other word counts only at
// the start, before a year or an episode number ("Sample.2019.1080p"): it cannot
// be told from the mark anywhere else.
func SampleWord(name string, titles ...string) (inTitle, outside bool) {
	// Release names leave an apostrophe out: "Grandmas.Sample".
	words := func(s string) []string {
		return strings.Fields(WholeName(strings.NewReplacer("'", "", "’", "").Replace(s)))
	}
	file := words(name)
	if !slices.Contains(file, "sample") {
		return false, false
	}
	var known [][]string
	other := func(s string) bool { return s != "sample" && strings.ContainsFunc(s, unicode.IsLetter) }
	add := func(w []string) {
		if slices.Contains(w, "sample") && slices.ContainsFunc(w, other) {
			known = append(known, w)
		}
	}
	for _, n := range titles {
		w := words(n)
		add(w)
		if len(w) > 1 && isArticle(w[0]) {
			add(w[1:])                             // "Free.Sample" for "The Free Sample"
			add(append(slices.Clone(w[1:]), w[0])) // "Sample, The"
		}
	}
	// The longest first, so "The Free Sample" is not read as "Free Sample".
	slices.SortStableFunc(known, func(a, b []string) int { return len(b) - len(a) })
	for _, w := range known {
		for i := 0; i+len(w) <= len(file); i++ {
			if slices.Equal(file[i:i+len(w)], w) {
				file, inTitle = slices.Replace(file, i, i+len(w), ""), true
				break
			}
		}
	}
	if len(file) > 1 && file[0] == "sample" && reAfterTitle.MatchString(file[1]) &&
		slices.ContainsFunc(titles, func(t string) bool { return slices.Equal(words(t), []string{"sample"}) }) {
		file[0], inTitle = "", true
	}
	return inTitle, slices.Contains(file, "sample")
}
