package importer

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// grabWords folds a file's title into words, without the grab's group when
// it leads the name ("tv4a-housedragon"), and gives the names to compare
// them with: the grabbed release's title, then the Title's own names.
func grabWords(title, release string, h releasename.Hints, names []string) ([]string, []string) {
	w := mediafiles.FoldWords(title)
	rp := releasename.Parse(release, h)
	if g := mediafiles.FoldWords(rp.Group.Value); len(w) > 1 && len(g) == 1 && w[0] == g[0] {
		w = w[1:]
	}
	return w, append([]string{rp.Title.Value}, names...)
}

// gluedOf reports whether a word is a whole name written as one word,
// "housedragon" for "House of the Dragon". Only short words (of, the, der)
// may be left out, never a number, so a glued sequel is not its first part:
// "thegodfather" is not "The Godfather Part II", "toystory" not "Toy Story 3".
func gluedOf(name []string, word string) bool {
	var from func(j int, rest string, used int) bool
	from = func(j int, rest string, used int) bool {
		if j == len(name) {
			return rest == "" && used >= 2
		}
		if name[j] != "" && strings.HasPrefix(rest, name[j]) && from(j+1, rest[len(name[j]):], used+1) {
			return true
		}
		return skippable(name[j]) && from(j+1, rest, used)
	}
	return from(0, word, 0)
}

// skippable is a short word a glued name may leave out: up to three letters,
// and no number, in digits or in roman numerals.
func skippable(w string) bool {
	r := []rune(w)
	if len(r) > 3 || strings.Trim(w, "ivx") == "" {
		return false
	}
	return !slices.ContainsFunc(r, func(c rune) bool { return !unicode.IsLetter(c) })
}

// otherScript reports a title written only in another alphabet than every
// one of the Title's names, which no name match can read. A Title with a
// name in that alphabet was already compared, so there the file names
// something else.
func otherScript(title string, names []string) bool {
	latin := func(s string) (has, other bool) {
		for _, r := range s {
			if unicode.IsLetter(r) {
				if unicode.Is(unicode.Latin, r) {
					has = true
				} else {
					other = true
				}
			}
		}
		return has, other
	}
	if has, other := latin(title); has || !other {
		return false
	}
	for _, n := range names {
		if _, other := latin(n); other {
			return false
		}
	}
	return true
}

// grabbedMovie matches the only video of a grabbed download to its movie by
// the grabbed release's name when the file's own name did not match (m), or
// matched only by name with no year: the
// file hides the name, glues or shortens it, or writes it in another
// alphabet. A file whose name is any other name keeps m and is refused, so it
// never lands on a Title it names otherwise.
func grabbedMovie(c Candidate, p releasename.Result, m mediafiles.Match, t Target, ref mediafiles.TitleRef, videos int) mediafiles.Match {
	// A name with no year that only guessed this movie is vouched for by the
	// grab too, unless another movie of the library goes by that name (#1977).
	noYear := m.Conf == releasename.Guess && p.Year.Value == 0 && !namesOther(c.Path, p, ref, t.Others)
	if m.Title != nil && !noYear || t.ReleaseName == "" || videos != 1 || extraName(c.Path) {
		return m
	}
	names := append([]string{t.TitleName}, t.Aliases...)
	if rm, ok := grabbedSameName(p, t, ref, names); ok {
		return rm
	}
	if t.vouched(c, p, ref, names) {
		return mediafiles.Match{Title: &ref, Conf: releasename.Likely, Detail: "the movie the download was grabbed for (" + ref.Name + ")"}
	}
	// "Local title (The Thing) (1982)": the Title's own name in brackets, with
	// its year, names the movie as surely as the grab does.
	own := strings.TrimSpace(p.Title.Value)
	if own != "" && namesOther(c.Path, p, ref, t.Others) {
		return m // the file is another movie in the library
	}
	bracketed := t.Year != 0 && bracketedName(c.Path, own, names) &&
		slices.Contains(mediafiles.FoldWords(filepath.Base(c.Path)), strconv.Itoa(t.Year))
	// "La Cosa (1982)": a local name with the movie's own year, which no
	// other movie in the library has, is the movie the grab was for, as
	// Radarr takes the grab's movie for its files. A name in an alphabet the
	// movie already has a name in was compared, so it names another movie.
	local := t.Year != 0 && p.Year.Value == t.Year && !(nonLatin(own) && !otherScript(own, names)) && !longerName(own, names)
	if own != "" && !bracketed && !local && !gluedMovie(own, t.ReleaseName, names) && !otherScript(own, names) {
		return m
	}
	if p.Year.Value != 0 && t.Year != 0 && p.Year.Value != t.Year {
		return m // the file names another year: maybe another movie of that name
	}
	rm := mediafiles.MatchTitle(releasename.Parse(t.ReleaseName, releasename.Hints{Size: c.Size}), []mediafiles.TitleRef{ref})
	if rm.Title == nil {
		return m
	}
	// The grab vouches for the Title, not the file; never surer than likely.
	if rm.Conf == releasename.Sure {
		rm.Conf = releasename.Likely
	}
	rm.Detail = "the movie the download was grabbed for (" + rm.Detail + ")"
	return rm
}

var reBracketed = regexp.MustCompile(`\(([^()]+)\)`)

// bracketedName reports a file that sets one of the Title's names apart in
// brackets inside the name it gives, as local releases write "La Cosa (The
// Thing)". Brackets past the name (an episode's title, tags) do not count.
func bracketedName(path, title string, names []string) bool {
	own := " " + releasename.CleanName(title) + " "
	for _, b := range reBracketed.FindAllStringSubmatch(filepath.Base(path), -1) {
		in := releasename.CleanName(b[1])
		if in != "" && strings.Contains(own, " "+in+" ") &&
			slices.ContainsFunc(names, func(n string) bool { return releasename.SameName(n, in) }) {
			return true
		}
	}
	return false
}

// namesOther reports a file whose name, or its name without the parts in
// brackets ("La Casa del Drago (House of the Dragon)"), matches another Title
// of the library. One that fits only with its letters written out ("Bø" for
// "Boe") does not count when the grabbed one fits as spelled.
func namesOther(path string, p releasename.Result, grabbed mediafiles.TitleRef, others []mediafiles.TitleRef) bool {
	if len(others) == 0 {
		return false
	}
	if o := mediafiles.MatchTitle(p, others).Title; o != nil && !mediafiles.SpelledCloser(p, grabbed, *o) {
		return true
	}
	base := filepath.Base(path)
	bare := reBracketed.ReplaceAllString(base, " ")
	if bare == base {
		return false
	}
	bp := releasename.Parse(bare, releasename.Hints{Show: p.IsShow()})
	o := mediafiles.MatchTitle(bp, others).Title
	return o != nil && !mediafiles.SpelledCloser(bp, grabbed, *o)
}

// longerName reports a title that starts with one of the movie's names and
// goes on: "The Thing Called Love" is another movie than "The Thing".
func longerName(own string, names []string) bool {
	w := mediafiles.FoldWords(own)
	return slices.ContainsFunc(names, func(n string) bool {
		nw := mediafiles.FoldWords(n)
		return len(nw) > 0 && len(w) > len(nw) && slices.Equal(w[:len(nw)], nw)
	})
}

// nonLatin reports a name with a letter outside the Latin alphabet.
func nonLatin(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) }) >= 0
}

// gluedMovie reports a movie file named with the movie's whole name glued
// into one word. A run of its words is no short name for a movie, as it is
// for a show: "Dune" is the first part of "Dune: Part Two", another movie.
func gluedMovie(title, release string, names []string) bool {
	w, names := grabWords(title, release, releasename.Hints{}, names)
	return len(w) == 1 && slices.ContainsFunc(names, func(n string) bool { return gluedOf(mediafiles.FoldWords(n), w[0]) })
}

// grabbedSameName takes a file named exactly like the grabbed release when
// the Title's name fits it but the year is off by up to two, or a subtitle
// follows the name ("I Spit on Your Grave 3 Mein ist die Rache" for "I Spit
// on Your Grave 3"). The grab ties the release to the Title, so the same name
// in the file is the grabbed movie, never surer than likely. A subtitle only
// counts after a name of two words or more, so "Dune" never takes "Dune Part
// Two", and a number after the name is a sequel, not a subtitle.
func grabbedSameName(p releasename.Result, t Target, ref mediafiles.TitleRef, names []string) (mediafiles.Match, bool) {
	rp := releasename.Parse(t.ReleaseName, releasename.Hints{})
	own := releasename.CleanName(p.Title.Value)
	if own == "" || own != releasename.CleanName(rp.Title.Value) {
		return mediafiles.Match{}, false
	}
	y := p.Year.Value
	if y == 0 {
		y = rp.Year.Value
	}
	if d := y - t.Year; y != 0 && t.Year != 0 && (d > 2 || d < -2) {
		return mediafiles.Match{}, false
	}
	q := p
	q.Year = releasename.Field[int]{}
	try := func() (mediafiles.Match, bool) {
		m := mediafiles.MatchTitle(q, []mediafiles.TitleRef{ref})
		return m, m.Title != nil
	}
	m, ok := try()
	for _, n := range names {
		for _, f := range releasename.NameForms(n) {
			if ok {
				break
			}
			if len(strings.Fields(f)) >= 2 && strings.HasPrefix(own, f+" ") && !sequelWord(strings.Fields(own[len(f)+1:])[0]) {
				q.Title.Value = f
				m, ok = try()
			}
		}
	}
	if !ok {
		return mediafiles.Match{}, false
	}
	m.Conf = releasename.Likely
	m.Detail = "the movie the download was grabbed for (" + ref.Name + ")"
	return m, true
}

// sequelWord is a word that starts another part of a series after a name:
// a number, a roman numeral, or "part"/"chapter" ("I Spit on Your Grave 2").
func sequelWord(w string) bool {
	if w == "part" || w == "chapter" || w == "teil" || w == "kapitel" || strings.Trim(w, "ivx") == "" {
		return true
	}
	return strings.IndexFunc(w, func(r rune) bool { return !unicode.IsDigit(r) }) < 0
}
