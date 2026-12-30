package releasename

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Episode names, as matchers compare them: a name read from a file or a
// Release against the names the details source gives.

const (
	// minCut is how many letters and digits a name cut short with "..."
	// must keep to agree with the name it starts.
	minCut = 10
)

var (
	// rePartNumber is the part number at the end of the name of an episode
	// in parts: "(1)", "(Part 1)", "Part 1", "Pt. 2", "Part I", "Part One".
	rePartNumber = regexp.MustCompile(`(?i)[\s,:;-]*(?:\(\s*(?:(?:part|pt\.?)\s*)?([0-9]{1,2}|[ivx]{1,5}|one|two|three|four|five|six|seven|eight|nine|ten)\s*\)|\b(?:part|pt\.?)\s*([0-9]{1,2}|[ivx]{1,5}|one|two|three|four|five|six|seven|eight|nine|ten))\s*$`)
	// reEpisodePart is a part number written as an episode of the story
	// before it: "Imaginationland, Episode II". The mark between them keeps
	// "Episode 2" and "The Lost Episode 2" the names they are.
	reEpisodePart = regexp.MustCompile(`(?i)\s*[,:;(-]\s*episode\s+([0-9]{1,2}|[ivx]{1,5}|one|two|three|four|five|six|seven|eight|nine|ten)\s*\)?\s*$`)
	// reRomanEnd is a Roman numeral ending a name: "Dreamland II".
	reRomanEnd = regexp.MustCompile(`(?i)[\s,:;-]+([ivx]{1,5})$`)
	// rePlaceholder is an episode name that names no episode in letters
	// and digits: a stand-in a source uses before the real name is known.
	rePlaceholder = regexp.MustCompile(`^(?:tba|tbd|tbc|tobeannounced|untitled|episode\d*|ep\d+|folge\d+|\d+)$`)
	reDigits      = regexp.MustCompile(`\d+`)
)

var partWords = []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}

// plainTitle is a name in letters and digits alone, in lower case.
func PlainTitle(s string) string { return strings.ReplaceAll(CleanName(s), " ", "") }

// NameForm is an episode name as names are compared: plain, plain with a
// part number left off, the part number (0 for none), whether it was cut
// short with "...", and whole: plain with a leading article kept. Story is
// Base without a numeral that repeats the part number ("dreamland" for
// "Dreamland II (2)"), "" when it ends in none: it may be the story's own
// ("World War II (2)"), so it counts only between two equal part numbers.
type NameForm struct {
	Plain, Base, Whole string
	Story              string
	Part               int
	Cut                bool
}

// formOf is a name read from a file. It is kept even when it reads like a
// stand-in ("TBA", "1969"): an episode may really be called that, and a
// name dropped would leave the file to its numbers alone.
func FormOf(s string) NameForm {
	s = strings.TrimSpace(s)
	var f NameForm
	if c, ok := strings.CutSuffix(s, "..."); ok {
		s, f.Cut = c, true
	} else if c, ok := strings.CutSuffix(s, "…"); ok {
		s, f.Cut = c, true
	}
	f.Plain = PlainTitle(s)
	f.Base = f.Plain
	// A word put first keeps CleanName from reading a leading article away.
	f.Whole = strings.ReplaceAll(strings.TrimPrefix(CleanName("x "+s), "x "), " ", "")
	if m := rePartNumber.FindStringSubmatchIndex(s); m != nil {
		word := s[max(m[2], m[4]):max(m[3], m[5])]
		if n := PartValue(word); n > 0 {
			base := s[:m[0]]
			if r := reRomanEnd.FindStringSubmatchIndex(base); r != nil && PartValue(base[r[2]:r[3]]) == n {
				f.Story = PlainTitle(base[:r[0]])
			}
			f.Part, f.Base = n, PlainTitle(base)
		}
	} else if m := reEpisodePart.FindStringSubmatchIndex(s); m != nil {
		if n, base := PartValue(s[m[2]:m[3]]), PlainTitle(s[:m[0]]); n > 0 && base != "" {
			f.Part, f.Base = n, base
		}
	}
	return f
}

// sourceForm is an episode name the details source gives.
// A stand-in name there ("TBA", "Episode 2") names no episode, so it is
// read as none.
func SourceForm(s string) NameForm {
	f := FormOf(s)
	if rePlaceholder.MatchString(f.Plain) {
		return NameForm{}
	}
	return f
}

// partValue is a part number written in digits, Roman numerals (to X and
// a little past) or a word; 0 when it is none.
func PartValue(s string) int {
	s = strings.ToLower(s)
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	if i := slices.Index(partWords, s); i >= 0 {
		return i + 1
	}
	val := map[byte]int{'i': 1, 'v': 5, 'x': 10}
	n := 0
	for i := 0; i < len(s); i++ {
		v := val[s[i]]
		if i+1 < len(s) && val[s[i+1]] > v {
			n -= v
		} else {
			n += v
		}
	}
	return n
}

// agrees says the name f read from a file is the episode name e, compared
// in letters and digits alone. A part number may be written "(1)", "Part
// 1" or "Part I", and Sonarr leaves it off a two-part episode it keeps in
// one file ("Pilot" for "Pilot (1)"), so the names agree on the name
// before it when both have the same part number or one side has none; two
// different part numbers never agree. A name cut short agrees with the
// start of a name when at least minCut letters and digits are left
// (episodeIndex.agree also wants it to start no other episode's name).
func (f NameForm) Agrees(e NameForm) bool {
	switch {
	case f.Plain == "" || e.Plain == "":
		return false
	case f.Part > 0 && e.Part > 0 && f.Part != e.Part:
		return false
	case f.Plain == e.Plain: // also "If...", when that is the whole name
		return true
	case f.Cut:
		return len(f.Plain) >= minCut && strings.HasPrefix(e.Plain, f.Plain)
	case f.Part > 0 || e.Part > 0:
		return f.Base != "" && f.Base == e.Base || f.Loosely(e)
	}
	return false
}

// Loosely says two names are the same part of one story only when a
// numeral of one is read as its part number ("Dreamland (2)", "Dreamland II
// (2)"). It may be a sequel's instead, so a closer name goes first.
func (f NameForm) Loosely(e NameForm) bool {
	return f.Part > 0 && f.Part == e.Part && f.Base != e.Base && f.Base != "" && e.Base != "" && (f.Story == e.Base || f.Base == e.Story)
}

// Closeness ranks names that agree: the very same name, then the same part
// of a story, then that with a numeral left out, then a part number on one
// side only.
func (f NameForm) Closeness(e NameForm) int {
	switch {
	case f.Plain == e.Plain:
		return 3
	case f.Part > 0 && f.Part == e.Part && f.Base == e.Base:
		return 2
	case f.Loosely(e):
		return 1
	}
	return 0
}

// same says two names are one name: equal, or one name with the same part
// number written two ways. Placing a file by its name alone needs this. A
// name cut short ("Until We Meet Again...") is the same only as a name equal
// to it, with or without the "..."; byTitle also wants it to start no other
// episode's name.
func (f NameForm) Same(e NameForm) bool {
	return f.Plain != "" && (f.Plain == e.Plain || !f.Cut && f.Part > 0 && f.Part == e.Part && f.Base != "" && f.Base == e.Base)
}

// standInNumber is the number a stand-in name gives ("Episode 3": 3); -1
// for a real name, or a stand-in with no number ("TBA").
func StandInNumber(s string) int {
	p := PlainTitle(s)
	if !rePlaceholder.MatchString(p) {
		return -1
	}
	if n, err := strconv.Atoi(reDigits.FindString(p)); err == nil {
		return n
	}
	return -1
}
