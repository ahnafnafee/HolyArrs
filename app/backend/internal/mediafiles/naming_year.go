package mediafiles

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

func endsWithBracketedYear(title, year string) bool {
	if year == "" || title == "" {
		return false
	}
	t := strings.TrimSpace(title)
	return strings.HasSuffix(t, "("+year+")") || strings.HasSuffix(t, "["+year+"]")
}

// repeatedTitleYear reports whether a bracketed {year} group (or a wrapped
// {(year)} / {[year]} token when wrapped is true) directly follows a title
// token whose rendered value already ends with that same year in brackets.
func repeatedTitleYear(before, inner string, vals map[string]string, wrapped bool) bool {
	if !strings.HasPrefix(inner, "{") || !strings.HasSuffix(inner, "}") || strings.Count(inner, "{") != 1 {
		return false
	}
	yt := parseTok(inner[1 : len(inner)-1])
	if yt.word != "year" {
		return false
	}
	if wrapped && !((yt.pre == "(" && yt.suf == ")") || (yt.pre == "[" && yt.suf == "]")) {
		return false
	}
	trimmed := strings.TrimRight(before, " ._-")
	if !strings.HasSuffix(trimmed, "}") {
		return false
	}
	open := strings.LastIndexByte(trimmed, '{')
	if open < 0 {
		return false
	}
	pt := parseTok(trimmed[open+1 : len(trimmed)-1])
	if pt.word != "title" && pt.word != "sort_title" && pt.word != "title_year" && pt.word != "sort_title_year" {
		return false
	}
	pt.clean = pt.clean && vals[keyOldWords] != "" // a Clean name shows its year without the brackets
	return endsWithBracketedYear(tokValue(pt, vals), vals["year"])
}

// reTitleTail is what a title carries in brackets behind its name, such as
// " (US)" or " (2005)", and reTitleOwnYear a year at its very end.
var (
	reTitleTail    = regexp.MustCompile(`(?: *\([^()]+\))+$`)
	reTitleOwnYear = regexp.MustCompile(` *\(\d{4}\)$`)
	reSortMark     = regexp.MustCompile("['’‘`:?,](\\s|$|(?:s|m|t|ve|ll|d|re)\\s)")
	reAccent       = regexp.MustCompile(`[\x{0300}-\x{036F}]`)
	sortSigns      = strings.NewReplacer("(", "", ")", "", "[", "", "]", "", "{", "", "}", "", "&", "and", "/", " ")
)

// sortTitleYear is the sort title with the year behind it, as Sonarr writes
// it: the article goes in front of what the title has in brackets, so
// "The Office (US)" becomes "Office, The (US) (2005)", and a title that
// already ends with a year gets no second one.
func sortTitleYear(f NameFacts, year string) string {
	name := strings.TrimSpace(f.Title)
	tail := reTitleTail.FindString(name)
	if tail == name { // the brackets are the whole name
		tail = ""
	}
	t := sortTitleIn(strings.TrimSuffix(name, tail), f.lang) + tail
	if t == "" || year == "" || reTitleOwnYear.MatchString(t) {
		return t
	}
	return t + " (" + year + ")"
}

// cleanSortTitleYear is a sort title with its year the way Sonarr's Clean
// word writes it, "Love Death and Robots 2019": the only comma left is the
// one in front of a moved article, as in "Office, The US 2005".
func cleanSortTitleYear(v string) string {
	if i := strings.LastIndex(v, ", "); i > 0 && isArticle(reTitleTail.ReplaceAllString(v[i+2:], "")) {
		return cleanSigned(v[:i]) + ", " + cleanSigned(v[i+2:])
	}
	return cleanSigned(v)
}

func cleanSigned(v string) string {
	v = reSortMark.ReplaceAllString(sortSigns.Replace(v), "$1")
	v = norm.NFC.String(reAccent.ReplaceAllString(norm.NFD.String(v), ""))
	parts := strings.Fields(v)
	kept := parts[:0]
	for _, p := range parts {
		if len(p) > 1 || !strings.Contains("-,!~=@", p) {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " ")
}

// isArticle says w is an article a sort title moves, in any language.
func isArticle(w string) bool {
	for _, list := range articles {
		for _, a := range list {
			if strings.TrimSpace(a) == w {
				return true
			}
		}
	}
	return false
}
