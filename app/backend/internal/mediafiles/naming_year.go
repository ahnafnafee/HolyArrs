package mediafiles

import "strings"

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
	if pt.word != "title" && pt.word != "sort_title" && pt.word != "title_year" {
		return false
	}
	return endsWithBracketedYear(tokValue(pt, vals), vals["year"])
}
