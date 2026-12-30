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
	seasonMark = regexp.MustCompile(`^[\s._\-–]*[Ss](\d{1,2})([Ee]0*(\d{1,3}))`)
	// Episode numbers right after the name: "01", "01v2", "1-6", "01 ~ 06", "01   03".
	// Three digits at most, so a year or a size ("1080p") is never one.
	afterNumbers = regexp.MustCompile(`^[\s._\-–~]*(?:(?i:e|eps?|episodes?)[\s._]*)?(\d{1,3})(?:\s*(?:[-–~]|to)\s*(?i:e|ep)?\s*(\d{1,3})|\s+(\d{1,3})\b)?([vV][0-4])?(?:\b|$)`)
	gluedNumber  = regexp.MustCompile(`^\s*-(\d{1,3})(?:[vV]\d)?(?:[\s._\[(]|$)`)
	mayBeGlued   = regexp.MustCompile(`[\p{L}\p{N}]\s*-\d{1,3}(?:[vV]\d)?(?:[\s._\[(]|$)`)
	endsInExt    = regexp.MustCompile(`^\.[A-Za-z]\w{1,3}$`)
	moreNumbers  = regexp.MustCompile(`^(?:[vV]\d)?[\s._]*(?:[-–~]|to\b|\d{1,3}(?:[\s._]|$))`)
	nthSeason    = regexp.MustCompile(`(?i)^[\s._\-–]*(\d{1,2})(?:st|nd|rd|th)[\s._]+Season\b`)
	// "Part 1 (Episodes 7-12)" after the name: some episodes of the season.
	partOfSeason = regexp.MustCompile(`(?i)^[\s._\-–]*(?:(Part|Pt)[\s._]*\d{1,2}[\s._]*)?[\[(]\s*(?:Episodes?|Eps?)[\s._]*(\d{1,3})\s*[-–~]\s*\d{1,3}\s*[\])]`)
	actNamed     = regexp.MustCompile(`(?i)-\s+Act\s?\d{1,2}\b`)
	// Some of the season only: "Part 2", "Vol 2", "(05)" or
	// "(05-08)"; or none of it: "OVA", "Special 1", "Soundtrack".
	someOfSeason = regexp.MustCompile(`(?i)^[\s._\-–]*(?:(?:Parts?|Pt|Act|Cour|Vol(?:ume)?|No)[\s._]*(?:\d{1,2}|[IVX]{1,4}|One|Two|Three|Four)\b|\d(?:st|nd|rd|th)[\s._]+(?:Cour|Half)\b|(?:OVA|OAD|SP\d*|Specials?|Bonus|OST|Soundtrack|NC(?:OP|ED)\d*)\b|(?:[\p{L}']+[\s._]+){1,3}Special[\s._]*\d|[\[(]\s*\d{1,2}(?:v\d)?\s*[\])]|[\[(]\s*0*(?:[2-9]|[1-9]\d+)\s*[-–~]\s*\d{1,3}\s*[\])]|#\d)`)
	// "(121-180)" and "(Episodes 121-180)": a season by its running numbers.
	runningRange = regexp.MustCompile(`(?i)^[\s._\-–]*[\[(]\s*(?:(?:Episodes?|Eps?)[\s._]*)?0*(\d{2,3})\s*[-–~]\s*0*(\d{2,3})\s*[\])]`)
	// "(01-12)" and "(Episodes 1-6)": the season's own, from its start.
	fromStart = regexp.MustCompile(`(?i)^[\s._\-–]*[\[(]\s*(?:(?:Episodes?|Eps?)[\s._]*)?0*1\s*[-–~]\s*0*(\d{1,3})\s*[\])]`)
	// "S5 - 05" is "S05E05".
	dashedMark = regexp.MustCompile(`(?i)^[\s._\-–]*(?:S|Season[\s._]*)(\d{1,2})\s+-\s+(\d{1,3})\b`)
	seasonOnly = regexp.MustCompile(`(?i)^[\s._\-–]*(?:S|Season[\s._]*)(\d{1,2})\b`)
	// A number or a season mark right after the name: "[05]", "1x05", "S04", "(12-19)".
	numberNext = regexp.MustCompile(`(?i)^[\s._\-–]*[\[(]?\s*(?:s|season)?[\s._]*\d{1,3}\b`)
	// A half number ("03.5", "03.5v2") is a recap between two episodes, not the
	// third; "03.4K" and "03.7th.Heaven" are the third.
	halfNumber = regexp.MustCompile(`^\.\d(?:[^\p{L}\d]|[vV]\d|$)`)
)

// namedSeason is a "<show name> <season name>" found in a Release name: where
// the season name starts and ends in it, which show it is and how the numbers
// after the name count.
type namedSeason struct {
	from       int // where the show's name starts, after any group
	start, end int
	title      *TitleRef
	counts     []seasonCount // by season; more than one when an arc runs on into the next season
	typed      bool          // a person gave the name, so how it counts is not in doubt
}

// seasonCount says the season's first episode is number first after the name.
type seasonCount struct{ season, first int }

// alone says the name is one season's only, counted from 1.
func (ns namedSeason) alone() bool { return len(ns.counts) == 1 && ns.counts[0].first == 1 }

// of is the season that number n after the name falls in.
func (ns namedSeason) of(n int) (seasonCount, bool) {
	for _, c := range slices.Backward(ns.counts) {
		if n >= c.first {
			return c, true
		}
	}
	return seasonCount{}, false
}

// add takes in one more season of the same name; what a person gave wins.
func (ns *namedSeason) add(c seasonCount, typed bool) {
	i, had := slices.BinarySearchFunc(ns.counts, c.season, func(a seasonCount, n int) int { return a.season - n })
	switch {
	case !had:
		ns.counts = slices.Insert(ns.counts, i, c)
	case typed:
		ns.counts[i] = c
	}
	ns.typed = ns.typed || typed
}

// inOrder says each later season starts at a later number: two seasons that
// both count from 1 leave it open which one a number means.
func (ns namedSeason) inOrder() bool {
	for i := 1; i < len(ns.counts); i++ {
		if ns.counts[i].first <= ns.counts[i-1].first {
			return false
		}
	}
	return len(ns.counts) > 0
}

// ParseForLibrary reads a Release name as releasename.Parse does, but when it
// is a show name ("<show> <season name>") and a show in lib has a season of
// that name, it reads it as that season of that show: episode numbers or
// ranges after the name are episodes of the season, and none means the whole
// season. Shows name seasons this way ("Show Rising 1-6") instead of "S02",
// and a stray "S01E01" after the name is the name's season. A name that
// already matches a show as it stands is left alone.
func ParseForLibrary(name string, h releasename.Hints, lib []TitleRef) releasename.Result {
	if h.Show && !h.Music {
		if spaced := spaceGluedNumber(name, lib); spaced != name {
			p := ParseForLibrary(spaced, h, lib)
			p.Original = name
			return p
		}
	}
	if file, ok := releasename.QuotedFile(name); ok && h.Show && !h.Music {
		p := ParseForLibrary(file, h, lib)
		p.Original = name
		return p
	}
	p := releasename.Parse(name, h)
	if !h.Show || h.Music || !slices.ContainsFunc(lib, func(t TitleRef) bool { return t.hasSeasonNames() }) {
		return p
	}
	m := MatchTitle(p, lib)
	act := actNamed.MatchString(name) // "Show - Act 2" may be a season called so
	if m.Title != nil && !act && len(m.Title.SeasonWords) == 0 {
		return p
	}
	n, ok := readNamedSeason(name, h, lib)
	switch {
	case m.Title == nil && ok, act && ok:
		return n.read
	case m.Title != nil && n.stated && n.show == m.Title.ID:
		// The show has this as another name too, but a person said what the
		// numbers after it mean.
		if !ok {
			return noNumbers(p)
		}
		return n.read
	}
	return p
}

// noNumbers is a reading that gives no episodes, for a name whose numbers are
// known not to be the show's own but fit none of its seasons.
func noNumbers(p releasename.Result) releasename.Result {
	if p.Show != nil {
		p.Kind.Value, p.Show = releasename.KindEpisode, &releasename.ShowNumbers{Conf: p.Show.Conf}
	}
	return p
}

// namedReading is a name read by a season's name: before is how many numbers
// after the name belong to earlier seasons, and stated says how the name
// counts is known, not worked out; it is set also when the name was not read.
type namedReading struct {
	read   releasename.Result
	before int
	stated bool
	show   int64
}

// readNamedSeason reads a name that gives a show of lib and one of its season
// names as that season of that show.
func readNamedSeason(name string, h releasename.Hints, lib []TitleRef) (namedReading, bool) {
	ns, ok := findNamedSeason(name, lib)
	if !ok {
		return namedReading{}, false
	}
	if m := runningRange.FindStringSubmatch(name[ns.end:]); m != nil && m[1] != "1" && m[1] != "01" && ns.alone() && !ns.typed {
		front := name[:ns.start]
		if ns.from == 0 { // running numbers are read after a [group] only
			front = "[x] " + strings.ReplaceAll(front, ".", " ")
		}
		read := releasename.Parse(fmt.Sprintf("%s- %s-%s %s", front, m[1], m[2], name[ns.end+len(m[0]):]), h)
		if ns.from == 0 {
			read.Group = releasename.Parse(name, h).Group
		}
		if t := MatchTitle(read, lib).Title; t != nil && t.ID == ns.title.ID && read.Show != nil && len(read.Show.Absolute) > 1 {
			show := *read.Show
			show.SeasonGiven = ns.counts[0].season
			read.Original, read.Show = name, &show
			return namedReading{read: read, show: t.ID}, true
		}
	}
	written, seasons, before := seasonNameRewritten(name, ns)
	given := 0 // the season number a pack has beside the name
	if m := seasonOnly.FindStringSubmatch(name[ns.end:]); m != nil {
		given, _ = strconv.Atoi(m[1])
	}
	read := releasename.Parse(written, h)
	if m := MatchTitle(read, lib); len(seasons) == 0 || !read.IsShow() || m.Title == nil || m.Title.ID != ns.title.ID {
		return namedReading{stated: ns.typed, show: ns.title.ID}, false
	}
	read.Original = name
	if show := *read.Show; slices.Equal(show.Seasons, seasons) {
		show.SeasonByName = true
		if given > 1 && given != seasons[0] {
			show.SeasonGiven = given
		}
		read.Show = &show
	}
	return namedReading{read, before, ns.typed, ns.title.ID}, true
}

// spaceGluedNumber writes "<show> <season name>-9" as "... - 9" when that is
// also a name of the show, so the number is read the same way in both
// spellings: with a space it is a running number, not the season's ninth.
// A half number and a range stay as they are.
func spaceGluedNumber(name string, lib []TitleRef) string {
	if !mayBeGlued.MatchString(name) { // looking for season names costs more
		return name
	}
	ns, ok := findNamedSeason(name, lib)
	if !ok {
		return name
	}
	rest := name[ns.end:]
	m := gluedNumber.FindStringSubmatchIndex(rest)
	if m == nil || halfNumber.MatchString(rest[m[3]:]) || moreNumbers.MatchString(rest[m[3]:]) || !nameMatch(ns.title, releasename.CleanName(name[ns.from:ns.end])) {
		return name
	}
	tail := rest[m[3]:]
	if v := strings.IndexAny(tail, "._"); v >= 0 && v <= 2 && !endsInExt.MatchString(tail[v:]) {
		tail = tail[:v] + " " + tail[v+1:] // "9.[1080p]": the number ends at a space
	}
	return name[:ns.end] + " - " + rest[m[2]:m[3]] + tail
}

// findNamedSeason looks for a show's name followed straight away by one of
// its season names, at the start of the Release name (a group tag before it is
// skipped). Other words between them, or a season name elsewhere in the name,
// do not count. The longest season name wins, then the first in the name; one
// that two seasons share says neither, unless a person said at which number
// each of them starts.
func findNamedSeason(name string, lib []TitleRef) (namedSeason, bool) {
	skip := 0
	for {
		g := leadingGroup.FindString(name[skip:])
		if g == "" {
			break
		}
		skip += len(g)
	}
	// Each run of words that may be a season's name, by its clean form: the
	// number of words before it and in it. Looking the season names up here
	// first keeps the costly show name check to the few shows with a hit.
	spans := nameWords.FindAllStringIndex(name[skip:], -1)
	runs := map[string][][2]int{}
	for k := 1; k < len(spans) && k <= 8; k++ { // a show name is a few words
		for m := 1; m <= 6 && k+m <= len(spans); m++ {
			c := releasename.CleanName(name[skip+spans[k][0] : skip+spans[k+m-1][1]])
			runs[c] = append(runs[c], [2]int{k, m})
		}
	}
	var best namedSeason
	bestWords := 0
	for i := range lib {
		t := &lib[i]
		if t.Kind != "show" {
			continue
		}
		for sn := range t.namesOfSeasons() {
			for _, r := range runsOf(runs, sn.Name) {
				k, m := r[0], r[1]
				start := skip + spans[k][0]
				if m < bestWords || m == bestWords && (best.title != t || start > best.start) || !nameMatch(t, releasename.CleanName(name[skip:start])) {
					continue
				}
				if m != bestWords || start != best.start {
					best, bestWords = namedSeason{from: skip, start: start, end: skip + spans[k+m-1][1], title: t}, m
				}
				best.add(seasonCount{sn.season, max(sn.First, 1)}, sn.typed)
			}
		}
	}
	return best, best.inOrder()
}

// runsOf is the runs of words that are a season's name in any way releases
// write it: "Tethe'alla" is also "Tethealla".
func runsOf(runs map[string][][2]int, name string) (out [][2]int) {
	for _, form := range releasename.NameForms(name) {
		out = append(out, runs[form]...)
	}
	return out
}

// seasonNameRewritten spells the season name as the season number, with the
// episode numbers after it in the form the name reader knows: "Show Rising
// 1-6" is "Show S02E01-E06", "Show Rising" is "Show S02". It also gives the
// seasons written and how many numbers after the name come before them; no
// seasons when it leaves the name as it is.
func seasonNameRewritten(name string, ns namedSeason) (string, []int, int) {
	head, rest, only := name[:ns.start], name[ns.end:], ns.counts[0].season
	if m := nthSeason.FindStringSubmatch(rest); m != nil {
		if n, _ := strconv.Atoi(m[1]); n != only || !ns.alone() {
			return name, nil, 0
		}
		rest = rest[len(m[0]):] // "- 3rd Season 01-03" of the third season
	}
	if m := dashedMark.FindStringSubmatch(rest); m != nil {
		rest = " S" + m[1] + "E" + m[2] + rest[len(m[0]):]
	}
	if m := partOfSeason.FindStringSubmatch(rest); m != nil {
		// "Part 1 (Episodes 1-6)" and "(Episodes 7-12)" are not the whole
		// season, and whether they count from its start is not known.
		if n, _ := strconv.Atoi(m[2]); m[1] != "" || n != 1 || !ns.alone() {
			return name, nil, 0
		}
	}
	if m := fromStart.FindStringSubmatch(rest); m != nil && ns.alone() {
		if to, _ := strconv.Atoi(m[1]); to > 1 {
			return fmt.Sprintf("%sS%02dE01-E%02d %s", head, only, to, rest[len(m[0]):]), []int{only}, 0
		}
	}
	if someOfSeason.MatchString(rest) {
		return name, nil, 0
	}
	if m := seasonOnly.FindStringSubmatch(rest); m != nil {
		if n, _ := strconv.Atoi(m[1]); n != 1 {
			if slices.ContainsFunc(ns.counts, func(c seasonCount) bool { return c.season == n }) {
				only = n
			}
			return fmt.Sprintf("%sS%02d%s", head, only, rest[len(m[0]):]), []int{only}, 0
		}
	}
	if m := seasonMark.FindStringSubmatchIndex(rest); m != nil {
		given, _ := strconv.Atoi(rest[m[2]:m[3]])
		n, _ := strconv.Atoi(rest[m[6]:m[7]])
		switch tail := rest[m[1]:]; {
		case given != 1 && slices.ContainsFunc(ns.counts, func(c seasonCount) bool { return c.season == given }):
			only = given // "Big Bang Mission S04E01" of an arc that seasons 3 and 4 share
		case given != 1 && ns.typed:
			return name, nil, 0 // another season is meant, or another count
		case !ns.alone():
			// Groups start again from S01, so the number is the arc's.
			c, ok := ns.of(n)
			if !ok || moreNumbers.MatchString(tail) || tail != "" && strings.ContainsAny(tail[:1], "Ee") {
				return name, nil, 0
			}
			return fmt.Sprintf("%sS%02dE%02d%s", head, c.season, n-c.first+1, tail), []int{c.season}, c.first - 1
		}
		return fmt.Sprintf("%sS%02d%s", head, only, rest[m[4]:]), []int{only}, 0
	}
	// "3v3" is a match, not version 3 of episode 3.
	if m := afterNumbers.FindStringSubmatch(rest); m != nil && (m[4] == "" || len(m[1]) > 1 || m[2] != "") {
		from, _ := strconv.Atoi(m[1])
		to := from
		for _, s := range m[2:4] {
			if s != "" {
				to, _ = strconv.Atoi(s)
			}
		}
		tail := rest[len(m[0]):]
		c, ok := ns.of(from)
		if last, _ := ns.of(to); !ok || last != c || to < from || halfNumber.MatchString(tail) {
			// Not read as anything: a backwards range ("6-1"), a recap ("03.5")
			// and a run over two seasons.
			return name, nil, 0
		}
		before := c.first - 1
		if to == from {
			return fmt.Sprintf("%sS%02dE%02d%s %s", head, c.season, from-before, m[4], tail), []int{c.season}, before
		}
		return fmt.Sprintf("%sS%02dE%02d-E%02d %s %s", head, c.season, from-before, to-before, m[4], tail), []int{c.season}, before
	}
	if ns.alone() {
		return fmt.Sprintf("%sS%02d%s", head, only, rest), []int{only}, 0
	}
	// The whole arc: every season it runs over, when they are all known.
	last := ns.counts[len(ns.counts)-1].season
	if ns.counts[0].first != 1 || last-only != len(ns.counts)-1 {
		return name, nil, 0
	}
	// Only a bare name is the whole arc, not "[05]", "OVA - 01" or an air day.
	one := releasename.Parse(fmt.Sprintf("%sS%02d%s", head, only, rest), releasename.Hints{Show: true})
	if one.Kind.Value != releasename.KindSeasonPack || numberNext.MatchString(rest) {
		return name, nil, 0
	}
	var seasons []int
	for n := only; n <= last; n++ {
		seasons = append(seasons, n)
	}
	return fmt.Sprintf("%sS%02d-S%02d%s", head, only, last, rest), seasons, 0
}
