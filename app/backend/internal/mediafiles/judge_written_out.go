package mediafiles

import (
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// spelling is how a Title's names fit a release name.
type spelling int

const (
	fitsNot     spelling = iota // or in a way this file does not compare
	fitsWritten                 // only with letters written out ("Bø" for "Boe")
	fitsSpelled
)

func spellingOf(t *TitleRef, names []string) spelling {
	fit := fitsNot
	for _, n := range append([]string{t.Name}, t.Aliases...) {
		for _, want := range names {
			if releasename.WrittenOut(n, want) {
				fit = fitsWritten
			} else if releasename.SameName(n, want) {
				return fitsSpelled
			}
		}
	}
	return fit
}

// titleReadings are the clean names a parse may give its Title, the plain one
// first.
func titleReadings(p releasename.Result) []string {
	name := releasename.CleanName(p.Title.Value)
	// "Local title / Original title" (RuTracker): either side may be the name.
	names := []string{name}
	if strings.Contains(p.Title.Value, " / ") {
		for _, part := range strings.Split(p.Title.Value, " / ") {
			if c := releasename.CleanName(part); c != "" {
				names = append(names, c)
			}
		}
	}
	// The title with its kana spelled out is a second name to try.
	if p.KanaTitle != "" {
		names = append(names, releasename.CleanName(p.KanaTitle))
	}
	if w := releasename.AmpReading(name); w != "" {
		names = append(names, w)
	}
	// "[Group] Title (2005)": an anime movie name puts its group first. The
	// parse keeps that bracket in the title, as a title may be bracketed
	// itself ("[REC]"), so the name without the group is a second name to try.
	if g := releasename.CleanName(p.Group.Value); g != "" {
		if rest, ok := strings.CutPrefix(name, g+" "); ok {
			names = append(names, rest)
		}
	}
	return names
}

// SpelledCloser says whether a release name fits t as spelled and other only
// with its letters written out: "Boe" is "Boe" before it is "Bø".
func SpelledCloser(p releasename.Result, t, other TitleRef) bool {
	names := titleReadings(p)
	return spellingOf(&other, names) == fitsWritten && spellingOf(&t, names) == fitsSpelled
}

// spelledFirst puts the Titles that fit only with their letters written out
// last, and leaves out those the year in the release name does not point to,
// unless nothing else fits.
func spelledFirst(p releasename.Result, names []string, cands []*TitleRef) []*TitleRef {
	if len(cands) < 2 {
		return cands
	}
	var first, written []*TitleRef
	for _, t := range cands {
		if spellingOf(t, names) != fitsWritten {
			first = append(first, t)
		} else if d := t.Year - p.Year.Value; d >= -1 && d <= 1 {
			written = append(written, t)
		}
	}
	if len(first) == 0 {
		return cands
	}
	// Two shows of one name and year stay open, but not for one that is only
	// written that way: the spelled one of that year has it.
	if y := p.Year.Value; y > 0 && slices.ContainsFunc(first, func(t *TitleRef) bool { return t.Year == y }) {
		written = slices.DeleteFunc(written, func(t *TitleRef) bool { return t.Year == y })
	}
	return append(first, written...)
}

// artistSpelled is t, or the artist really called want when t is that only
// with its letters written out: "moe" is the band moe. before it is MØ.
func artistSpelled(lib []TitleRef, t *TitleRef, want string) *TitleRef {
	names := []string{want}
	if spellingOf(t, names) != fitsWritten {
		return t
	}
	for i := range lib {
		if lib[i].Kind == "artist" && spellingOf(&lib[i], names) == fitsSpelled {
			return &lib[i]
		}
	}
	return t
}
