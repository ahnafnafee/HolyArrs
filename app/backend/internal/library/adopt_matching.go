package library

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

var folderBrackets = regexp.MustCompile(`\[[^\[\]]*\]`)
var folderBracketYear = regexp.MustCompile(`^\[\s*(?:18|19|20)\d{2}\s*\]$`)
var technicalParentheses = regexp.MustCompile(`\([^()]*\)`)
var releaseDelimiters = strings.NewReplacer("[", " ", "]", " ", "(", " ", ")", " ")
var trailingReleaseToken = regexp.MustCompile(`(?i)\s+(?:\d{3,4}[pi]|[48]k|blu-?ray|web-?dl|webrip|b[dr]rip|dvdrip|x26[45]|h26[45]|hevc|av1)$`)

// folderAudioWords are music format tags such as "[FLAC 24-96]" or "[MP3 320]".
var folderAudioWords = regexp.MustCompile(`(?i)^\s*(?:flac|mp3|alac|ogg|opus|wav|ape|dsd|hi-?res|web|cd|vinyl|\d{2}[ -]?bit|\d{2}[-/]\d{2,3}|320|v0)(?:$|[\s._-])`)
var folderReleaseWords = regexp.MustCompile(`(?i)(?:^|[\s._-])(?:\d{3,4}[pi]|[48]k|blu-?ray|web-?dl|webrip|b[dr]rip|dvdrip|x26[45]|h26[45]|hevc|av1|hdr10\+?|hdr|sdr|dv|aac|dts|atmos)(?:$|[\s._-])`)

// matchingFolderName removes release annotations from lookup text, leaving
// disk paths untouched. A bracketed year remains available to the parser.
func matchingFolderName(s string) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, ".", " ")), " ")
	s = technicalParentheses.ReplaceAllStringFunc(s, func(part string) string {
		if isTechnicalAnnotation(part) {
			return " "
		}
		return part
	})
	s = strings.Join(strings.Fields(s), " ")
	if !strings.Contains(s, "[") {
		return s
	}
	clean := folderBrackets.ReplaceAllStringFunc(s, func(part string) string {
		if folderBracketYear.MatchString(part) {
			return "[" + strings.TrimSpace(strings.Trim(part, "[]")) + "]"
		}
		return " "
	})
	clean = strings.Join(strings.Fields(clean), " ")
	title := clean
	if m := ReFolderYear.FindStringSubmatch(clean); m != nil {
		title = m[1]
	}
	// In names such as [REC] (2007), the bracketed text is the title itself.
	// The "²" of "[REC]² (2009)" is no title either; the "½" of "8½" is.
	if strings.Trim(title, " -_()[]0123456789⁰¹²³⁴⁵⁶⁷⁸⁹") == "" {
		for _, part := range folderBrackets.FindAllString(s, -1) {
			inner := strings.Trim(part, "[]")
			if !folderBracketYear.MatchString(part) && !folderReleaseWords.MatchString(inner) && !folderAudioWords.MatchString(inner) {
				return strings.TrimSpace(part + " " + clean)
			}
		}
		// A title of digits only, such as "5_55" for "5:55", is the
		// title itself when every bracket is a format tag.
		if strings.Trim(title, " -_()[]") != "" {
			return clean
		}
		return s
	}
	return clean
}

func hasTechnicalParentheses(s string) bool {
	for _, part := range technicalParentheses.FindAllString(s, -1) {
		if isTechnicalAnnotation(part) {
			return true
		}
	}
	return false
}

func isTechnicalAnnotation(part string) bool {
	// Parenthetical subtitles may mention formats too: "Life in 4K"
	// is not a release block. Require a technical marker at its start.
	m := folderReleaseWords.FindStringIndex(strings.TrimSpace(strings.Trim(part, "()")))
	return m != nil && m[0] == 0
}

// Only trim terminal release markers, preserving words inside a title.
func cleanReleaseTitle(s string, editions bool) string {
	for i := 0; i < 8; i++ {
		clean := trailingReleaseToken.ReplaceAllString(s, "")
		if editions {
			clean = releaseEdition.ReplaceAllString(clean, "")
		}
		if clean == s || strings.TrimSpace(clean) == "" {
			break
		}
		s = clean
	}
	return strings.TrimSpace(s)
}

// folderName reads "Name (Year)" and its usual variants from a folder
// name; a release-style name goes through the release parser.
func FolderName(s string) (string, int) {
	title, year := folderNameRaw(s)
	return LeadingArticle(title), year
}

var reTrailingArticle = regexp.MustCompile(`(?i)^(.+?)\s*,\s*(the|an|a)((?:\s*\([^()]+\))*)$`)

// LeadingArticle turns the sorted form "Matrix, The" into "The Matrix", and
// "Office, The (US)" into "The Office (US)".
func LeadingArticle(t string) string {
	if m := reTrailingArticle.FindStringSubmatch(strings.TrimSpace(t)); m != nil {
		return m[2] + " " + m[1] + m[3]
	}
	return t
}

func folderNameRaw(s string) (string, int) {
	s, _ = releasename.CutEditionTags(s)
	releaseEvidence := folderReleaseWords.MatchString(releaseDelimiters.Replace(s))
	s = matchingFolderName(s)
	if m := ReFolderYear.FindStringSubmatch(s); m != nil {
		y, _ := strconv.Atoi(m[2])
		return cleanReleaseTitle(strings.Trim(m[1], " -._"), releaseEvidence), y
	}
	p := releasename.Parse(s, releasename.Hints{})
	if p.Title.Value != "" && p.Year.Value != 0 {
		return p.Title.Value, p.Year.Value
	}
	// A release parser may reject an edition before the year. Recover only
	// with a single year and a technical tail, never from a bare numeric title.
	if title, year := packReleaseFacts(s); year != 0 {
		return cleanReleaseTitle(strings.ReplaceAll(title, "_", " "), true), year
	}
	return strings.Trim(s, " -._"), 0
}
