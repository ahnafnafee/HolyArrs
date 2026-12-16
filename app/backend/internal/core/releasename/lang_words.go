package releasename

import "strings"

// allLangWords reports whether every "-" or "+" part of s is a language
// word, so "[Hindi-English]" at the end reads as languages too.
func allLangWords(s string) bool {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '+' })
	for _, p := range parts {
		if !isLangWord(p) {
			return false
		}
	}
	return len(parts) > 0
}

// subTag says t is a joined subtitle tag such as "swesub" or "nlsubs", so
// "HUN.SWESUB" still reads Hungarian.
func subTag(t string) bool {
	return len(t) > 4 && (strings.HasSuffix(t, "sub") || strings.HasSuffix(t, "subs"))
}

// subList says the list of languages around toks[i] is about subtitles: a
// subtitle word stands before or after the whole list ("CZ.EN.FR.SUBS").
func subList(toks []string, i int, isSub func(string) bool) bool {
	for _, step := range []int{-1, 1} {
		j := i + step
		for j >= 0 && j < len(toks) && (listedLangCodes[toks[j]] != "" || isLangWord(toks[j])) {
			j += step
		}
		if j < 0 || j >= len(toks) {
			continue
		}
		switch strings.ToLower(toks[j]) {
		case "titulky", "tit", "napisy", "forced", "hardsub", "hardsubs", "hc":
			return true
		}
		if isSub(toks[j]) {
			return true
		}
	}
	return false
}

// ReadsLanguage reports whether Release names can show the language code at all.
func ReadsLanguage(code string) bool {
	for _, words := range []map[string]string{langWords, moreLangWords} {
		for _, c := range words {
			if c == code {
				return true
			}
		}
	}
	return false
}

// isLangWord says t (any case) is a language word or code.
func isLangWord(t string) bool {
	if _, ok := upperLangCodes[t]; ok {
		return true
	}
	t = strings.ToLower(t)
	_, a := langWords[t]
	_, b := moreLangWords[t]
	return a || b
}
