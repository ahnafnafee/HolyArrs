package mediafiles

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// keyOldWords in a word's values keeps the title words as they were before
// they followed the old apps' rules for Clean names and years.
const keyOldWords = "\x00oldwords"

var (
	reEndYear   = regexp.MustCompile(` *\(\d{4}\)$`)
	reCleanMark = regexp.MustCompile("['’‘`:?,]((?:s|m|t|ve|ll|d|re)? |$)")
	reCleanLone = regexp.MustCompile(` [-–—,!~=@](?: [-–—,!~=@])* `)
	cleanSigns  = strings.NewReplacer("&", "and", "/", " ", "(", "", ")", "", "[", "", "]", "", "{", "", "}", "",
		`"`, "", "*", "", "<", "", ">", "", "|", "", "İ", "I")
)

// cleanName writes a movie, show or episode name as the old apps' Clean words
// do, so files that came from them keep their names: "Law & Order" gives "Law
// and Order", "The Office (US)" gives "The Office US".
func cleanName(v string) string {
	parts := strings.Split(cleanSigns.Replace(v), "ς") // no accent, but FoldAccents changes it
	for i := range parts {
		parts[i] = releasename.FoldAccents(parts[i])
	}
	v = strings.Join(strings.Fields(strings.Join(parts, "ς")), " ")
	v = reCleanMark.ReplaceAllStringFunc(v, func(m string) string {
		_, n := utf8.DecodeRuneInString(m)
		return m[n:]
	})
	return strings.Join(strings.Fields(reCleanLone.ReplaceAllString(v, " ")), " ")
}

// cleanWord is v, the value of t, as t's Clean word writes it.
func cleanWord(t tok, v string, vals map[string]string) string {
	if vals[keyOldWords] != "" || (t.word != "title" && t.word != "title_year" && t.word != "episode_title") {
		return cleanTitle(v)
	}
	if t.word == "title_year" && reEndYear.MatchString(vals["title"]) {
		v = vals["title"] // it has its year already
	}
	return cleanName(v)
}
