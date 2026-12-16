package mediafiles

import (
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

var spanishVersionChoices = []string{releasename.SpanishSpain, releasename.SpanishLatin}

// spanishFit says how a Spanish version meets the Pick rules, as frenchFit:
// 0 wanted, 1 not known from the name, 2 a known version not wanted, -1 the
// rules do not ask for one.
func spanishFit(version string, rules PickRulesBody) int {
	want := rules.Language.SpanishVersions
	if len(want) == 0 || !slices.Contains(rules.Language.Wanted, "es") {
		return -1
	}
	switch {
	case version == "":
		return 1
	case slices.Contains(want, version), version == releasename.SpanishBoth:
		return 0 // both dubs hold the wanted one
	}
	return 2
}

// spanishVersion checks a Release's Spanish version against the rules: a
// known version that is not wanted is refused; no version is allowed.
func (v *Verdict) spanishVersion(p releasename.Result, rules PickRulesBody) {
	sv := releasename.SpanishVersion(p.Original)
	switch spanishFit(sv, rules) {
	case 0:
		v.add("hard", "spanish_version", "pass", spanishWord(sv)+" is a wanted Spanish version", 0)
	case 1:
		if slices.Contains(p.Languages, "es") {
			v.add("hard", "spanish_version", "warn", "no Spanish version in the name", 0)
		}
	case 2:
		v.add("hard", "spanish_version", "fail", "Spanish version "+spanishWord(sv)+" not wanted", 0)
	}
}

func spanishWord(v string) string {
	switch v {
	case releasename.SpanishSpain:
		return "Castilian (Spain)"
	case releasename.SpanishLatin:
		return "Latin American"
	}
	return "Castilian and Latin American"
}

// spanishBetter compares the Spanish versions of a Release and the current
// file, as frenchBetter.
func spanishBetter(rel releasename.Result, rules PickRulesBody, cur *Current) int {
	if cur == nil || cur.parse == nil {
		return 0
	}
	r := spanishFit(releasename.SpanishVersion(rel.Original), rules)
	c := spanishFit(releasename.SpanishVersion(cur.parse.Original), rules)
	switch {
	case r < 0 || r == c:
		return 0
	case r == 0:
		return 1
	case c == 0:
		return -1
	}
	return 0
}
