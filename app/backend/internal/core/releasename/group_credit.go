package releasename

import (
	"regexp"
	"strings"
	"unicode"
)

// reCreditTail matches the tags in a last bracket or parenthesis with the
// group after a spaced hyphen: "(2160p WEB-DL H265 English - HONE)". Words
// may follow the bracket: a File's inspected facts are added there.
var reCreditTail = regexp.MustCompile(`[(\[]([^()\[\]]*)\s+-\s+([^()\[\]]+?)\s*[)\]]([^()\[\]]*)$`)

// creditGroup reads the group out of a last bracket that lists the tags and
// ends with " - GROUP". It returns the group and where the " - GROUP" part
// starts and ends, or "" when the bracket is not such a list. Several words
// after the hyphen credit an encoder before the group ("DarQ HONE"); the last
// word is the group. The tags before the hyphen must be many enough to tell
// this from a title such as "(Part 1 - Finale)", and only tags may follow.
func creditGroup(s string) (group string, start, end int) {
	m := reCreditTail.FindStringSubmatchIndex(s)
	if m == nil {
		return "", 0, 0
	}
	tags := 0
	for _, w := range reSeparators.Split(s[m[2]:m[3]], -1) {
		if isTag(w) {
			tags++
		}
	}
	words := strings.Fields(s[m[4]:m[5]])
	if tags < 3 || len(words) == 0 || len(words) > 3 || notGroup(words) {
		return "", 0, 0
	}
	for _, w := range strings.Fields(s[m[6]:m[7]]) {
		if !isTag(w) {
			return "", 0, 0
		}
	}
	return words[len(words)-1], m[3], m[5]
}

// notGroupWords end a note about the video, sound or subtitles that the tag
// reader does not know ("Collectors Edition", "ESub").
var notGroupWords = setOf("cut", "edition", "version", "collection", "enhanced", "white", "uncensored", "sdr",
	"audio", "commentary", "dub", "dubs", "sub", "subs", "subbed", "subtitle", "subtitles", "subtitled",
	"esub", "msub", "vostfr", "netflix")

// reMeasure matches a size, rate, channel count or file version: "700MB",
// "60 fps", "10-bit", "6CH", "v2".
var reMeasure = regexp.MustCompile(`(?i)^(?:\d*-?(?:[kmg]b|[km]bps|fps|ch|bits?)|v\d)$`)

// notGroup says the words after the hyphen are an edition, a language or
// another tag. They then stay in the name and are read as before.
func notGroup(words []string) bool {
	last := words[len(words)-1]
	low := strings.ToLower(last)
	if isTag(last) || strings.Contains(last, ".") || !strings.ContainsFunc(last, unicode.IsLetter) ||
		notGroupWords[low] || subTag(low) || reMeasure.MatchString(last) || allLangWords(last) || listedLangCodes[last] != "" {
		return true
	}
	var r Result
	flags := map[string]bool{}
	readTags(&r, words, flags, Hints{})
	return len(r.Languages)+len(r.Edition)+len(r.HDR.Value)+len(flags) > 0
}
