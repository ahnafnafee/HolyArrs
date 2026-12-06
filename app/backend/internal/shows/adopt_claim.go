package shows

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// unlinked is m with no episodes, for the reason why, keeping the season
// its numbers name for the checks after.
// The parts of a claim-pass reason that leftoverReason reads back.
const (
	whyOtherLayout  = "the numbers follow another layout"
	whyNumbersAlone = "this file's numbers alone place nothing"
)

func unlinked(m fileMatch, check, why string) fileMatch {
	return fileMatch{check: check, why: why, season: m.season, numbered: m.numbered}
}

// claim gives each episode to one file and fills the files in. Three
// checks come first, each leaving files alone with the reason:
//   - A season where more files' episode names disagree with the numbers
//     TheTVDB keeps than agree is numbered another way here: those numbers
//     place none of them.
//   - A season where some file's episode name puts it on another episode
//     than its numbers say, or on none, numbers its episodes otherwise
//     here, so no file of it is placed by its numbers alone.
//   - When a file placed by its name and another file both claim an
//     episode, which is which is unknown: both are left alone.
//
// Then files whose names agree with their episodes go first, then files
// placed by their numbers alone, then the rest, the biggest file first in
// each: a file whose episode an earlier one holds is left alone. ms are
// the files' matches, in the same order.
func (x *episodeIndex) claim(files []library.AdoptEpisodeFile, ms []fileMatch) {
	outvoted(ms)
	shaky(ms)
	blocked := x.byNameClashes(ms)
	rank := func(c string) int {
		switch c {
		case checkAgree:
			return 0
		case checkNumber:
			return 1
		}
		return 2
	}
	order := make([]int, len(ms))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(rank(ms[a].check), rank(ms[b].check)) })
	held := map[[2]int]int{}
	for _, i := range order {
		m, f := ms[i], &files[i]
		f.Why = m.why
		if ep, ok := blocked[i]; ok {
			f.Why = "more than one file in this folder claims " + ep + ", and one of them only by its episode name; place them by hand"
			if m.check == checkByName || m.check == checkDisagree {
				f.Check = checkDisagree
			}
			continue
		}
		if len(m.idx) == 0 {
			if m.check == checkDisagree {
				f.Check = m.check
			}
			continue
		}
		if j := slices.IndexFunc(m.idx, func(j int) bool { _, ok := held[x.key(j)]; return ok }); j >= 0 {
			switch h := ms[held[x.key(m.idx[j])]].check; {
			case rank(h) == rank(m.check):
				f.Why = "a bigger file in this folder holds the same episode"
			case h == checkAgree:
				f.Why = "another file in this folder, whose episode name agrees with it, holds the same episode"
			default:
				f.Why = "another file in this folder holds the same episode by its numbers, while this file's episode name disagrees with them"
			}
			continue
		}
		for _, j := range m.idx {
			r := x.refs[j]
			held[x.key(j)] = i
			f.Keys = append(f.Keys, x.key(j))
			f.Episodes = append(f.Episodes, r.Label())
		}
		f.Check = m.check
	}
}

func (x *episodeIndex) key(j int) [2]int { return [2]int{x.refs[j].Season, x.refs[j].Episode} }

// outvoted leaves alone the files TheTVDB's numbers kept against their
// episode names in a season where such files outnumber the files whose
// names agree: the layout differs, not a few names.
func outvoted(ms []fileMatch) {
	agree, kept := map[int]int{}, map[int]int{}
	for _, m := range ms {
		switch {
		case !m.numbered:
		case m.check == checkAgree:
			agree[m.season]++
		case m.check == checkDisagree && len(m.idx) > 0:
			kept[m.season]++
		}
	}
	for i, m := range ms {
		if m.numbered && m.check == checkDisagree && len(m.idx) > 0 && kept[m.season] > agree[m.season] {
			ms[i] = unlinked(m, checkDisagree, fmt.Sprintf("in season %d more files' episode names disagree with their numbers (%d) than agree (%d), so "+whyOtherLayout+"; place it by hand", m.season, kept[m.season], agree[m.season]))
		}
	}
}

// shaky leaves alone the files placed by their numbers alone, or kept by
// them against their names, in a season where a file's name put it on
// another episode or on none.
func shaky(ms []fileMatch) {
	off := map[int]bool{}
	for _, m := range ms {
		if m.numbered && (m.check == checkByName || m.check == checkDisagree && len(m.idx) == 0) {
			off[m.season] = true
		}
	}
	for i, m := range ms {
		if m.numbered && off[m.season] && len(m.idx) > 0 && (m.check == checkNumber || m.check == checkDisagree) {
			check := m.check
			if check == checkNumber {
				check = ""
			}
			ms[i] = unlinked(m, check, fmt.Sprintf("in season %d other files' episode names put them on other episodes than their numbers, so "+whyNumbersAlone+"; place it by hand", m.season))
		}
	}
}

// byNameClashes is, for each file that claims an episode a file placed by
// its name also claims, the first such episode.
func (x *episodeIndex) byNameClashes(ms []fileMatch) map[int]string {
	claims := map[[2]int][]int{}
	for i, m := range ms {
		for _, j := range m.idx {
			claims[x.key(j)] = append(claims[x.key(j)], i)
		}
	}
	keys := slices.SortedFunc(maps.Keys(claims), func(a, b [2]int) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	blocked := map[int]string{}
	for _, k := range keys {
		by := claims[k]
		if len(by) < 2 || !slices.ContainsFunc(by, func(i int) bool { return ms[i].check == checkByName }) {
			continue
		}
		for _, i := range by {
			if _, ok := blocked[i]; !ok {
				blocked[i] = fmt.Sprintf("S%02dE%02d", k[0], k[1])
			}
		}
	}
	return blocked
}
