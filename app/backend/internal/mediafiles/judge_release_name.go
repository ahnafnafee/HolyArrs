package mediafiles

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A second reading of a movie name that matched no Title, for the
// anime-group style (#1977): "[Group] Name [BD][1080p]", "Name (BDRip …)",
// "Name MOVIE [BDrip]", "Name Sub [Grp][Grp2] v2". What is left must still
// be one of a Title's names in full.

var (
	reGroupSpan  = regexp.MustCompile(`\[[^\[\]]*\]|\([^()]*\)`)
	reCustomRip  = regexp.MustCompile(`(?i)[\s._-]+custom([\s._-]+(?:bd|bdrip|bluray|dvd|dvdrip|web)\b)`)
	reVersionTag = regexp.MustCompile(`^v\d$`)
)

// reading is a name with its group and tag parts left out. kept are the
// bracketed parts that stay; a Title may still drop those that only say
// its own name again ("Koroshiya 1 … (Ichi the Killer)").
type reading struct {
	base  string   // the name with the kept parts as plain words
	words []string // base's clean title words; nil when it reads as a show
	kept  []string // the clean words of each kept part
	src   []string // the name with the kept parts marked, for a second parse
}

// readAgain makes the reading once per name; ok is false when the name has
// no brackets and no "CUSTOM" tag, so plain scene names cost nothing more.
func readAgain(name string) (reading, bool) {
	s := reCustomRip.ReplaceAllString(name, "$1")
	if s == name && !strings.ContainsAny(s, "[(") {
		return reading{}, false
	}
	var r reading
	var b strings.Builder
	last := 0
	for i, loc := range reGroupSpan.FindAllStringIndex(s, -1) {
		span := s[loc[0]:loc[1]]
		b.WriteString(s[last:loc[0]])
		last = loc[1]
		if i == 0 && loc[0] == 0 && span[0] == '[' || droppable(span, afterGroup(s[:loc[0]])) {
			b.WriteByte(' ')
			continue
		}
		inner := span[1 : len(span)-1]
		r.kept = append(r.kept, releasename.CleanName(inner))
		r.src = append(r.src, b.String(), inner)
		b.WriteString(" " + inner + " ")
	}
	b.WriteString(s[last:])
	r.src = append(r.src, s[last:])
	r.base = b.String()
	r.words = titleWords(r.base)
	return r, true
}

// titleWords are the clean words of the title a name gives, with a trailing
// "movie", "sub" or "v2" left out; nil when it reads as a show.
func titleWords(name string) []string {
	p := releasename.Parse(name, releasename.Hints{})
	if p.IsShow() {
		return nil
	}
	words := strings.Fields(releasename.CleanName(p.Title.Value))
	for len(words) > 1 {
		w := words[len(words)-1]
		if w != "movie" && w != "sub" && !reVersionTag.MatchString(w) {
			break
		}
		words = words[:len(words)-1]
	}
	return words
}

// names says whether the reading is t, dropping kept parts that only repeat
// t's own words.
func (r reading) names(t *TitleRef) bool {
	if len(r.words) > 0 && nameMatch(t, strings.Join(r.words, " ")) {
		return true
	}
	if len(r.kept) == 0 {
		return false
	}
	known := map[string]bool{}
	for _, n := range append([]string{t.Name}, t.Aliases...) {
		for _, w := range strings.Fields(releasename.CleanName(n)) {
			known[w] = true
		}
	}
	var b strings.Builder
	dropped := false
	for i, k := range r.kept {
		b.WriteString(r.src[2*i])
		w := strings.Fields(k)
		if len(w) > 0 && !slices.ContainsFunc(w, func(x string) bool { return !known[x] }) {
			dropped = true
			b.WriteByte(' ')
			continue
		}
		b.WriteString(" " + r.src[2*i+1] + " ")
	}
	if !dropped {
		return false
	}
	b.WriteString(r.src[len(r.src)-1])
	words := titleWords(b.String())
	return len(words) > 0 && nameMatch(t, strings.Join(words, " "))
}

// afterGroup says a bracket follows another bracket or a subtitle word, where
// a one-word bracket is a group ("Sub [MovingLines][ProtoMekka]"). Right
// after the name it may be the name's own last word ("Ghost in the Shell
// [Arise]"), so it is kept there.
func afterGroup(before string) bool {
	before = strings.TrimRight(before, " ._-")
	if strings.HasSuffix(before, "]") || strings.HasSuffix(before, ")") {
		return true
	}
	f := strings.Fields(strings.ToLower(before))
	return len(f) > 0 && (f[len(f)-1] == "sub" || f[len(f)-1] == "subs")
}

// droppable says a bracketed part is not part of the movie's name: it holds
// tags or only a year, or it is a one-word group after another bracket.
// "(Part 2)" is neither.
func droppable(span string, group bool) bool {
	inner := span[1 : len(span)-1]
	if releasename.HasTag(inner) || strings.TrimSpace(inner) == "" {
		return true
	}
	return group && span[0] == '[' && !strings.ContainsAny(inner, " ._") && strings.IndexFunc(inner, unicode.IsLetter) >= 0
}

// nativeHead is a release name up to its first "(", cleaned, and whether the
// whole name has letters of another script.
func nativeHead(name string) (string, bool) {
	head, _, _ := strings.Cut(name, "(")
	return releasename.CleanName(head), strings.IndexFunc(name, func(c rune) bool { return c > unicode.MaxLatin1 && unicode.IsLetter(c) }) >= 0
}

// nativeThenSubtitle matches "<name in another script> <subtitle>", as in
// "ケルベロス 地獄の番犬 Kerberos Panzer Cops (1991)": one of the Title's
// names in a non-Latin script followed by the part after the colon of another.
// clean is the release name up to its first "(", cleaned.
func nativeThenSubtitle(t *TitleRef, clean string) bool {
	names := append([]string{t.Name}, t.Aliases...)
	for _, native := range names {
		if strings.IndexFunc(native, func(r rune) bool { return unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) }) < 0 {
			continue
		}
		a := releasename.NameForms(native)[0] // its clean name, kept: a search asks this of the whole library
		rest, ok := strings.CutPrefix(clean, a+" ")
		if !ok || a == "" {
			continue
		}
		if slices.ContainsFunc(names, func(n string) bool {
			_, sub, ok := strings.Cut(n, ":")
			return ok && releasename.CleanName(sub) == rest
		}) {
			return true
		}
	}
	return false
}
