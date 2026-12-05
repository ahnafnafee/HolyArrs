package mediafiles

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// plainSeasonName matches the names a season gets when it has none of its own.
var plainSeasonName = regexp.MustCompile(`(?i)^\s*(season|series|s)\s*\d+\s*$|^\s*(specials?|extras?)\s*$`)

// RealSeasonName says a season's name is a name in its own right ("Rising"),
// not just its number ("Season 2"), "Specials" or nothing. Only a real name
// is searched for and read from a Release name.
func RealSeasonName(name string) bool {
	return strings.TrimSpace(name) != "" && !plainSeasonName.MatchString(name)
}

// SeasonNamesOf maps the numbers of a show's seasons to their real names.
func SeasonNamesOf(parts []Part) map[int]string {
	var out map[int]string
	for _, p := range parts {
		if p.Kind != "season" || p.Number == nil || *p.Number <= 0 || !RealSeasonName(p.Name) {
			continue
		}
		if out == nil {
			out = map[int]string{}
		}
		out[*p.Number] = strings.TrimSpace(p.Name)
	}
	return out
}

var (
	nameWords    = regexp.MustCompile(`[\p{L}\p{N}]+`)
	leadingGroup = regexp.MustCompile(`^\s*[\[(][^\])]*[\])]\s*`)
	// A season mark right after the season's name ("S01E01"): the name wins.
	seasonMark = regexp.MustCompile(`^([\s._\-–]*)[Ss]\d{1,2}([Ee]\d)`)
	// Episode numbers right after the name: "01", "1-6", "01 ~ 06", "01   03".
	// Three digits at most, so a year or a size ("1080p") is never one.
	afterNumbers = regexp.MustCompile(`^[\s._\-–~]*(?:(?:e|ep|episodes?)[\s._]*)?(\d{1,3})(?:\s*(?:[-–~]|to)\s*(?:e|ep)?\s*(\d{1,3})|\s+(\d{1,3}))?(?:\b|$)`)
)

// namedSeason is a "<show name> <season name>" found in a Release name: where
// the season name starts and ends in it, and which show and season it is.
type namedSeason struct {
	start, end int
	title      *TitleRef
	season     int
}

// ParseForLibrary reads a Release name as releasename.Parse does, but when it
// is a show name ("<show> <season name>") and a show in lib has a season of
// that name, it reads it as that season of that show: episode numbers or
// ranges after the name are episodes of the season, and none means the whole
// season. Shows name seasons this way ("Show Rising 1-6") instead of "S02",
// and a stray "S01E01" after the name is the name's season. A name that
// already matches a show as it stands is left alone.
func ParseForLibrary(name string, h releasename.Hints, lib []TitleRef) releasename.Result {
	p := releasename.Parse(name, h)
	if !h.Show || h.Music || !slices.ContainsFunc(lib, func(t TitleRef) bool { return len(t.SeasonNames) > 0 }) {
		return p
	}
	if MatchTitle(p, lib).Title != nil {
		return p
	}
	ns, ok := findNamedSeason(name, lib)
	if !ok {
		return p
	}
	read := releasename.Parse(seasonNameRewritten(name, ns), h)
	if m := MatchTitle(read, lib); !read.IsShow() || m.Title == nil || m.Title.ID != ns.title.ID {
		return p
	}
	read.Original = name
	return read
}

// findNamedSeason looks for a show's name followed straight away by one of
// its season names, at the start of the Release name (a group tag before it is
// skipped). Other words between them, or a season name elsewhere in the name,
// do not count. The longest season name wins.
func findNamedSeason(name string, lib []TitleRef) (namedSeason, bool) {
	skip := 0
	for {
		g := leadingGroup.FindString(name[skip:])
		if g == "" {
			break
		}
		skip += len(g)
	}
	spans := nameWords.FindAllStringIndex(name[skip:], -1)
	var best namedSeason
	bestWords := 0
	for i := range lib {
		t := &lib[i]
		if t.Kind != "show" || len(t.SeasonNames) == 0 {
			continue
		}
		for k := 1; k < len(spans) && k <= 8; k++ { // a show name is a few words
			if !nameMatch(t, releasename.CleanName(name[skip:skip+spans[k][0]])) {
				continue
			}
			for n, sn := range t.SeasonNames {
				want := releasename.CleanName(sn)
				for m := 1; m <= 6 && k+m <= len(spans); m++ {
					if releasename.CleanName(name[skip+spans[k][0]:skip+spans[k+m-1][1]]) != want {
						continue
					}
					if m > bestWords {
						best, bestWords = namedSeason{skip + spans[k][0], skip + spans[k+m-1][1], t, n}, m
					}
					break
				}
			}
		}
	}
	return best, bestWords > 0
}

// seasonNameRewritten spells the season name as the season number, with the
// episode numbers after it in the form the name reader knows: "Show Rising
// 1-6" is "Show S02E01-E06", "Show Rising" is "Show S02".
func seasonNameRewritten(name string, ns namedSeason) string {
	head, rest := name[:ns.start], name[ns.end:]
	if m := seasonMark.FindStringSubmatchIndex(rest); m != nil {
		return fmt.Sprintf("%sS%02d%s", head, ns.season, rest[m[4]:])
	}
	if m := afterNumbers.FindStringSubmatch(rest); m != nil {
		from, _ := strconv.Atoi(m[1])
		to := 0
		for _, s := range m[2:] {
			if s != "" {
				to, _ = strconv.Atoi(s)
			}
		}
		tail := rest[len(m[0]):]
		switch {
		case to == 0:
			return fmt.Sprintf("%sS%02dE%02d %s", head, ns.season, from, tail)
		case to < from:
			// A backwards range ("6-1") is not read as anything.
			return name
		case to > from:
			return fmt.Sprintf("%sS%02dE%02d-E%02d %s", head, ns.season, from, to, tail)
		}
	}
	return fmt.Sprintf("%sS%02d%s", head, ns.season, rest)
}
