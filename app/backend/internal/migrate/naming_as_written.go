package migrate

import (
	"regexp"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// keptWord are their words with no exact one of ours that Settings > Naming
// takes. Custom Formats stays empty here, VideoDynamicRange gives the HDR
// type, AudioLanguagesAll is empty for English alone and 3D is empty for most files.
var keptWord = regexp.MustCompile(`(?i)\{[\[(\-._ ]*(Custom Formats|MediaInfo 3D|MediaInfo VideoDynamicRange|MediaInfo AudioLanguagesAll)(?::\d+)?[\]) \-._]*\}`)

// alsoWritten are their words with no translation that Settings > Naming
// writes as the old apps do, without their "...": the show name with or without its year, and an
// episode name cut to a length.
var alsoWritten = regexp.MustCompile(`\{[\[(\-._ ]*(Series (Clean)?TitleWithoutYear|Series CleanTitleYear|Episode (Clean)?Title:\d+)[\]) \-._]*\}`)

var (
	wordBraces   = regexp.MustCompile(`\{[^{}]*\}`)
	nameDot      = regexp.MustCompile(`([A-Za-z0-9])[._]([A-Za-z0-9])`)
	paddedNumber = regexp.MustCompile(`(\{[\[(\-._ ]*absolute):000?([\]) \-._]*\})`)
)

// spaced writes their words with spaces where a scene pattern has dots or
// underscores, as in {.Quality.Full}, so they are known by name. Our own
// words keep their underscores.
func spaced(p string) string {
	return wordBraces.ReplaceAllStringFunc(p, func(w string) string {
		if name, _, _ := strings.Cut(strings.Trim(w, "{}[]()-._ "), ":"); ourWords[name] {
			return w
		}
		return nameDot.ReplaceAllString(w, "$1 $2")
	})
}

// checkPattern says why Settings > Naming would refuse pat for the naming
// setting key, with every other setting at its default.
func checkPattern(key, pat string) error {
	n := mediafiles.NamingDefaults()
	setNaming(&n, key, pat)
	return n.Validate()
}

// keepAsWritten keeps their pattern p for the naming setting key when
// translatePattern places all but the keptWord and alsoWritten words and
// Settings > Naming takes the whole. The words keep their brackets, so
// " {[MediaInfo 3D]}" does not lose its space. apart are the words that stay
// empty or can give another text here.
func keepAsWritten(key, p string, words map[string]bool) (pat string, apart []string, why string, ok bool) {
	named := spaced(p)
	if _, why, ok = translatePattern(alsoWritten.ReplaceAllString(keptWord.ReplaceAllString(named, ""), ""), words); !ok {
		return "", nil, why, false
	}
	// The episode code and the running number as translatePattern writes
	// them: files of several episodes are named the same, and an episode with
	// no number gets no zeros.
	pat = strings.NewReplacer("S{season:00}E{episode:00}", "{episode}", "s{season:00}e{episode:00}", "{episode}").Replace(p)
	pat = paddedNumber.ReplaceAllString(pat, "$1$2")
	if err := checkPattern(key, pat); err != nil {
		return "", nil, err.Error(), false
	}
	for _, m := range keptWord.FindAllStringSubmatch(named, -1) {
		apart = append(apart, "{"+m[1]+"}")
	}
	return pat, apart, "", true
}
