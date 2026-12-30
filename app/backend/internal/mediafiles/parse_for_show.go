package mediafiles

import (
	"regexp"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// Numbering is how a group of files counts episodes after a season's name.
type Numbering int

const (
	NumberingUnsure    Numbering = iota
	NumberingBySeason            // from 1 in each season
	NumberingByRunning           // by the show's running numbers
	NumberingByName              // from 1 in the season named, which release names number another way
)

// ParseForShow reads the name of a file of one show whose episodes eps are
// known. It is releasename.Parse, except that a season given by its name
// ("Show Rising - 03") is read as that season when that gives episodes the
// season has. What the name says by itself comes first: an air day, a season
// number with that episode in it, or a name that is the show's own or another
// show's, one of others.
//
// The number after a season's name can also be a running number. by says which
// it is (see NumberingOf). When unsure, it is left as it stands if the season
// has an episode with that running number too. A name a person gave the season
// counts as that person said, whatever by is.
func ParseForShow(name string, h releasename.Hints, show TitleRef, others []TitleRef, order string, eps []EpisodeRef, by Numbering) releasename.Result {
	r := readForShow(name, h, show, others, order, eps)
	switch {
	case r.stated, by == NumberingBySeason && r.past:
		return r.read // also past the season's end: it is no running number
	case by == NumberingByName && r.own != nil:
		r.read.Show.SeasonByName = true
		return r.read
	}
	if len(r.found) == 0 || by == NumberingByRunning || by == NumberingUnsure && slices.ContainsFunc(r.running, func(e EpisodeRef) bool { return e.Season == r.found[0].Season }) {
		return r.plain
	}
	return r.read
}

// NumberingOf works out how the files of one download or folder count, from
// all their names. Wanted, the episodes the download was grabbed for, decides
// first; else a file that can only be a running number settles it. A running number
// from outside the season ("Show Rising - 01") speaks for running numbers when
// that episode is wanted, and for the season when only the season's is. Failing
// that, the reading that gives wanted episodes is the right one, and running
// numbers when files disagree. With wanted nil, or when it does not tell, it
// is unsure.
func NumberingOf(names []string, show TitleRef, others []TitleRef, order string, eps []EpisodeRef, wanted func(itemID int64) bool) Numbering {
	if !show.hasSeasonNames() {
		return NumberingUnsure
	}
	all := func(es []EpisodeRef) bool {
		return len(es) > 0 && !slices.ContainsFunc(es, func(e EpisodeRef) bool { return !wanted(e.ItemID) })
	}
	by, outside, past, named, unnamed := NumberingUnsure, false, false, false, false
	for _, name := range names {
		r := readForShow(name, releasename.Hints{}, show, others, order, eps)
		if len(r.found) == 0 {
			past = past || r.running != nil
			if r.own != nil && wanted != nil {
				other := all(r.alt) || all(r.running)
				named, unnamed = named || all(r.own) && !other, unnamed || other
			}
			continue
		}
		if wanted == nil {
			continue
		}
		season, running := all(r.found), all(r.running)
		switch out := r.running != nil && r.running[0].Season != r.found[0].Season; {
		case out && running:
			return NumberingByRunning
		case out && season:
			outside = true
		case running && !season:
			by = NumberingByRunning
		case season && !running && by == NumberingUnsure:
			by = NumberingBySeason
		}
	}
	switch {
	case named && !unnamed:
		return NumberingByName
	case outside:
		return NumberingBySeason
	case past:
		return NumberingByRunning
	}
	return by
}

// showReading is a file name read as it stands (plain) and with its season
// given by name (read). found is the season's episodes read gives, nil when
// that reading does not hold. running is the show's episodes with its numbers
// as running numbers, nil when they are not all such numbers, are the same
// episodes, or the name gives no season by name.
type showReading struct {
	plain, read    releasename.Result
	found, running []EpisodeRef
	stated         bool // read counts as a person said
	past           bool // the numbers are past the end of the season
	// own is the season's episodes by its own count and alt those release
	// names mean by the same numbers, when they differ; found is nil then.
	own, alt []EpisodeRef
}

func readForShow(name string, h releasename.Hints, show TitleRef, others []TitleRef, order string, eps []EpisodeRef) showReading {
	h.Show, show.Kind = true, "show"
	file := name
	if quoted, ok := releasename.QuotedFile(name); ok {
		name = quoted
	}
	name = spaceGluedNumber(name, []TitleRef{show})
	r := showReading{plain: releasename.Parse(name, h)}
	r.plain.Original = file
	if !show.hasSeasonNames() || r.plain.Kind.Value == releasename.KindDaily || MatchTitle(r.plain, others).Title != nil {
		return r
	}
	sh := r.plain.Show
	if sh == nil && r.plain.Year.Value > 0 {
		return r // "Show Rising 2 (2021)" may well be a movie
	}
	// "Show Rising E05" gives no season: the plain reading only takes it for
	// the first.
	given := sh != nil && len(sh.Seasons) > 0
	if given && slices.Equal(sh.Seasons, []int{1}) {
		bare := h
		bare.Show = false
		given = releasename.Parse(name, bare).Show != nil
	}
	act := actNamed.MatchString(name) // "Show - Act 2" may be a season called so
	if !given && !act && MatchTitle(r.plain, []TitleRef{{Name: show.Name, Kind: "show"}}).Title != nil {
		return r
	}
	n, ok := readNamedSeason(name, h, []TitleRef{show})
	if act && ok {
		r.plain = n.read
		sh = r.plain.Show
	}
	if given && ok && (sameSeason(sh.Seasons, n.read.Show.Seasons, eps) || len(sh.Seasons) > 1 && slices.Equal(sh.Seasons, n.read.Show.Episodes)) {
		// The name and the number say one season, so its own numbers count; and
		// "3rd Season 01-03" by itself reads as seasons 1 to 3.
		r.read, r.stated = n.read, true
		return r
	}
	if given {
		// Only S01 is ever a stand-in for the season named: groups start again
		// from it. Any other season is meant, also one the show does not have yet,
		// by release numbers unless a person named it.
		if sh.Special || !slices.Equal(sh.Seasons, []int{1}) && !(ok && n.stated) {
			return r
		}
		if found, _ := MatchEpisodes(r.plain, order, eps); len(found) > 0 && !n.stated {
			return r
		}
	}
	if !ok && n.stated && sh != nil {
		// "Big Bang Mission 11-12" over two seasons: not running numbers either.
		r.read, r.stated = noNumbers(r.plain), true
		return r
	}
	if ok && n.stated && isPack(n.read) && sh != nil && len(sh.Episodes)+len(sh.Absolute) > 0 {
		// The name gives no number of its season, so what else reads as one is not.
		r.read, r.stated = noNumbers(r.plain), true
		return r
	}
	read := n.read
	if !ok || isPack(read) || len(read.Show.Seasons) != 1 || len(read.Show.Episodes) == 0 {
		return r
	}
	// Both readings must agree on the numbers: "Show Rising 2 - 05" is not
	// episodes 2 to 5.
	if sh != nil && !slices.EqualFunc(slices.Concat(sh.Episodes, sh.Absolute), read.Show.Episodes, func(a, b int) bool { return a == b+n.before }) {
		switch {
		case n.stated && rangeOfEpisodes.MatchString(name):
			r.read, r.stated = read, true // "E12-E13"
		case n.stated:
			r.read, r.stated = noNumbers(r.plain), true
		}
		return r
	}
	read.Original = file
	if r.stated = n.stated; r.stated {
		r.read = read
		return r
	}
	// A file that release names count another way is left open below, so its
	// numbers are looked up both ways here.
	both := *read.Show
	both.SeasonByName = false
	read.Show = &both
	r.read = read
	season := read.Show.Seasons[0]
	found, _ := MatchEpisodes(read, order, eps)
	if len(found) == len(read.Show.Episodes) && !slices.ContainsFunc(found, func(e EpisodeRef) bool {
		// Release names that count this season another way (AltEpisode) could
		// mean either count. Another number for the season alone changes nothing.
		// An episode found by its title alone says nothing about the number.
		_, n := e.Named()
		return e.Season != season || n != e.Episode || !slices.Contains(read.Show.Episodes, n)
	}) {
		r.found = found
	} else if len(found) > 0 {
		own := both
		own.SeasonByName = true
		byOwn := read
		byOwn.Show = &own
		if mine, _ := MatchEpisodes(byOwn, order, eps); len(mine) == len(own.Episodes) && !slices.ContainsFunc(mine, func(e EpisodeRef) bool { return e.Season != season || !slices.Contains(own.Episodes, e.Episode) }) {
			r.own, r.alt = mine, found
		}
	}
	r.past = len(found) == 0
	if given {
		return r
	}
	if running := runningNumbers(read.Show.Episodes, eps); !slices.Equal(running, r.found) {
		r.running = running
	}
	return r
}

var rangeOfEpisodes = regexp.MustCompile(`(?i)\bE\d{1,3}\s*[-–~]\s*E\d`)

// sameSeason says the season a file gives by number is the one it gives by
// name, as the show numbers it or as release names do.
func sameSeason(given, named []int, eps []EpisodeRef) bool {
	if len(given) != 1 || len(named) != 1 {
		return false
	}
	return given[0] == named[0] || given[0] > 1 && slices.ContainsFunc(eps, func(e EpisodeRef) bool { return e.Season == named[0] && e.AltSeason == given[0] })
}

// runningNumbers is the regular episodes that have the running numbers nums,
// nil unless all do. Where the details source gives no running number, it is
// counted by place.
func runningNumbers(nums []int, eps []EpisodeRef) []EpisodeRef {
	inSeason := map[int]int{}
	for _, e := range eps {
		inSeason[e.Season]++
	}
	running := func(e EpisodeRef) int {
		if e.Absolute > 0 {
			return e.Absolute
		}
		n := e.Episode
		for season, count := range inSeason {
			if season > 0 && season < e.Season {
				n += count
			}
		}
		return n
	}
	var out []EpisodeRef
	for _, n := range nums {
		i := slices.IndexFunc(eps, func(e EpisodeRef) bool { return e.Season > 0 && running(e) == n })
		if i < 0 {
			return nil
		}
		out = append(out, eps[i])
	}
	return out
}
