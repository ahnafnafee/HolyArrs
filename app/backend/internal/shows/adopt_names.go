package shows

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Episode names, as the file matcher compares them: a name read from a
// file against the names the details source gives.

const (
	// minCut is how many letters and digits a name cut short with "..."
	// must keep to agree with the name it starts.
	minCut = 10
	// minClose is how many letters and digits both names need before a
	// close name may confirm an episode (see episodeIndex.close).
	minClose = 8
	// closeAt is the least similarity of a close name.
	closeAt = 0.8
)

var (
	// rePartNumber is the part number at the end of the name of an episode
	// in parts: "(1)", "(Part 1)", "Part 1", "Pt. 2", "Part I", "Part One".
	rePartNumber = regexp.MustCompile(`(?i)[\s,:;-]*(?:\(\s*(?:(?:part|pt\.?)\s*)?([0-9]{1,2}|[ivx]{1,5}|one|two|three|four|five|six|seven|eight|nine|ten)\s*\)|\b(?:part|pt\.?)\s*([0-9]{1,2}|[ivx]{1,5}|one|two|three|four|five|six|seven|eight|nine|ten))\s*$`)
	// rePlaceholder is an episode name that names no episode in letters
	// and digits: a stand-in a source uses before the real name is known.
	rePlaceholder = regexp.MustCompile(`^(?:tba|tbd|tbc|tobeannounced|untitled|episode\d*|ep\d+|folge\d+|\d+)$`)
	// reDigits is a run of digits in a plain name.
	reDigits = regexp.MustCompile(`\d+`)
)

var partWords = []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}

// plainTitle is a name in letters and digits alone, in lower case.
func plainTitle(s string) string { return strings.ReplaceAll(releasename.CleanName(s), " ", "") }

// nameForm is an episode name as names are compared: plain, plain with a
// part number left off, the part number (0 for none), whether it was cut
// short with "...", and whole: plain with a leading article kept.
type nameForm struct {
	plain, base, whole string
	part               int
	cut                bool
}

// formOf is a name read from a file. It is kept even when it reads like a
// stand-in ("TBA", "1969"): an episode may really be called that, and a
// name dropped would leave the file to its numbers alone.
func formOf(s string) nameForm {
	s = strings.TrimSpace(s)
	var f nameForm
	if c, ok := strings.CutSuffix(s, "..."); ok {
		s, f.cut = c, true
	} else if c, ok := strings.CutSuffix(s, "…"); ok {
		s, f.cut = c, true
	}
	f.plain = plainTitle(s)
	f.base = f.plain
	// A word put first keeps CleanName from reading a leading article away.
	f.whole = strings.ReplaceAll(strings.TrimPrefix(releasename.CleanName("x "+s), "x "), " ", "")
	if m := rePartNumber.FindStringSubmatchIndex(s); m != nil {
		word := s[max(m[2], m[4]):max(m[3], m[5])]
		if n := partValue(word); n > 0 {
			f.part, f.base = n, plainTitle(s[:m[0]])
		}
	}
	return f
}

// sourceForm is an episode name the details source gives.
// A stand-in name there ("TBA", "Episode 2") names no episode, so it is
// read as none.
func sourceForm(s string) nameForm {
	f := formOf(s)
	if rePlaceholder.MatchString(f.plain) {
		return nameForm{}
	}
	return f
}

// partValue is a part number written in digits, Roman numerals (to X and
// a little past) or a word; 0 when it is none.
func partValue(s string) int {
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
func (f nameForm) agrees(e nameForm) bool {
	switch {
	case f.plain == "" || e.plain == "":
		return false
	case f.part > 0 && e.part > 0 && f.part != e.part:
		return false
	case f.cut:
		return len(f.plain) >= minCut && strings.HasPrefix(e.plain, f.plain)
	case f.plain == e.plain:
		return true
	case f.part > 0 || e.part > 0:
		return f.base != "" && f.base == e.base
	}
	return false
}

// same says two names are one name: equal, or one name with the same part
// number written two ways. Placing a file by its name alone needs this. A
// name cut short ("Until We Meet Again...") is the same only as a name equal
// to it, with or without the "..."; byTitle also wants it to start no other
// episode's name.
func (f nameForm) same(e nameForm) bool {
	return f.plain != "" && (f.plain == e.plain || !f.cut && f.part > 0 && f.part == e.part && f.base != "" && f.base == e.base)
}

// sameAcrossSeasons says a file numbered in season, which its name put on
// the episodes idx, may go there: an episode in another season, when the
// show has the file's season, needs a name exactly its own, leading
// article and part number as written ("Reunion" is not "The Reunion").
func (x *episodeIndex) sameAcrossSeasons(idx []int, season int, names fileNames, k int) bool {
	if !slices.ContainsFunc(x.eps, func(e metadata.Episode) bool { return e.Season == season }) {
		return true
	}
	titles := append(slices.Clone(names.forCount(k)), names.whole)
	for _, j := range idx {
		if x.eps[j].Season != season && !slices.ContainsFunc(titles, func(t nameForm) bool { return t.whole != "" && t.whole == x.names[j].whole }) {
			return false
		}
	}
	return true
}

// titleAgrees says the episode name read from a file names the episode
// called ep.
func titleAgrees(file, ep string) bool { return formOf(file).agrees(sourceForm(ep)) }

// agree says the name f read from a file names episode i: the names agree,
// a name cut short starting no other episode's name, or f is close enough
// to confirm it.
func (x *episodeIndex) agree(f nameForm, i int) bool {
	if !f.agrees(x.names[i]) {
		return x.close(f, i)
	}
	return !f.cut || !x.startsAnother(f, i)
}

// startsAnother says the name f, cut short, starts the name of an episode
// other than i: it may be that one's name cut, not i's.
func (x *episodeIndex) startsAnother(f nameForm, i int) bool {
	for k, o := range x.names {
		if k != i && strings.HasPrefix(o.plain, f.plain) {
			return true
		}
	}
	return false
}

// standInNumber is the number a stand-in name gives ("Episode 3": 3); -1
// for a real name, or a stand-in with no number ("TBA").
func standInNumber(s string) int {
	p := plainTitle(s)
	if !rePlaceholder.MatchString(p) {
		return -1
	}
	if n, err := strconv.Atoi(reDigits.FindString(p)); err == nil {
		return n
	}
	return -1
}

// close says a name read from a file is close to episode i's name, though
// not the same: two sources may spell one name a little apart ("The
// Colour of Magic", "The Color of Magic"). It only confirms the episode a
// file's numbers give; it never moves a file to another. Both names have
// at least minClose letters and digits, the same digits in the same order
// and no two different part numbers; their similarity, one less the
// Levenshtein edit distance over the longer length, both in letters and
// digits, is at least closeAt (one edit in five); and every other
// episode's name is further from the file's name.
func (x *episodeIndex) close(f nameForm, i int) bool {
	e := x.names[i]
	if f.cut || len(f.plain) < minClose || len(e.plain) < minClose || f.part > 0 && e.part > 0 && f.part != e.part ||
		!slices.Equal(reDigits.FindAllString(f.plain, -1), reDigits.FindAllString(e.plain, -1)) {
		return false
	}
	s := similarity(f.plain, e.plain)
	if s < closeAt {
		return false
	}
	for k, o := range x.names {
		if k == i || o.plain == "" {
			continue
		}
		if f.agrees(o) || bestSimilarity(f.plain, o.plain) >= s && similarity(f.plain, o.plain) >= s {
			return false
		}
	}
	return true
}

// similarity is one less the Levenshtein distance of a and b over the
// longer length, in runes: 1 for the same, 0 for nothing alike.
func similarity(a, b string) float64 {
	ra, rb := []rune(a), []rune(b)
	n := max(len(ra), len(rb))
	if n == 0 {
		return 1
	}
	prev, cur := make([]int, len(rb)+1), make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			sub := prev[j-1]
			if ra[i-1] != rb[j-1] {
				sub++
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, sub)
		}
		prev, cur = cur, prev
	}
	return 1 - float64(prev[len(rb)])/float64(n)
}

// bestSimilarity is the most similarity two names of these lengths can
// have, which saves working it out for names far apart in length.
func bestSimilarity(a, b string) float64 {
	la, lb := len([]rune(a)), len([]rune(b))
	if n := max(la, lb); n > 0 {
		return 1 - float64(max(la, lb)-min(la, lb))/float64(n)
	}
	return 1
}

// fileNames is the episode name a file name gives: whole, and split into
// one name for each episode of a multi-episode file ("Pilot (1) + Pilot
// (2)"). One episode may itself be called "Fire + Ice", so the whole name
// is kept too.
type fileNames struct {
	text  string
	whole nameForm
	parts []nameForm
}

func namesOf(t string) fileNames {
	n := fileNames{text: t, whole: formOf(t)}
	if n.whole.plain == "" {
		return fileNames{}
	}
	for _, p := range strings.Split(t, " + ") {
		if f := formOf(p); f.plain != "" {
			n.parts = append(n.parts, f)
		}
	}
	return n
}

func (n fileNames) any() bool { return n.whole.plain != "" }

// forCount is the names to set against k episodes: the parts, when there
// are no more of them than episodes, else the whole name.
func (n fileNames) forCount(k int) []nameForm {
	if len(n.parts) > 0 && len(n.parts) <= k {
		return n.parts
	}
	return []nameForm{n.whole}
}
