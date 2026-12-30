package library

import (
	"cmp"
	"maps"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// asOld is an episode as an OldEpisode, so two lists of one show are compared
// by the rule that places an old app's files (sameEpisode).
func asOld(e mediafiles.Item) OldEpisode {
	r := mediafiles.RefOf(e)
	return OldEpisode{Season: r.Season, Number: r.Episode, AirDate: airDay(e), Title: r.Name}
}

// PairEpisodes says which episodes of another source's list (to) each episode
// here (from) is, by id, in episode order. One of them can be several there, as
// parts of it, and several can be one there. known are pairs an earlier list
// gave. The surest sign goes first: the air day and name; a known pair; the
// name, with its number or as the only one of that name; the number, on the
// same day or in a season both lists number alike; the day, when only one
// episode of each list aired on it; the number, unless it is plainly another
// episode. An episode left out has no match.
func PairEpisodes(from, to []mediafiles.Item, known map[int64]int64) map[int64][]int64 {
	type ends struct{ from, to int64 }
	links := map[ends]int{} // to the part it is, 0: all of it
	names := nameCounts(from)
	here, there := indexEpisodes(from), indexEpisodes(to)
	for _, e := range from {
		if id, part := sameEpisode(asOld(e), there, names); id != 0 {
			links[ends{e.ID, id}] = part
		}
	}
	namesTo := nameCounts(to)
	for _, e := range to {
		if id, part := sameEpisode(asOld(e), here, namesTo); id != 0 {
			links[ends{id, e.ID}] = max(part, links[ends{id, e.ID}])
		}
	}
	// Several on one are its parts; without part numbers they only share a
	// name and a day, and stay open.
	fromN, toN := map[int64]int{}, map[int64]int{}
	for l := range links {
		fromN[l.from]++
		toN[l.to]++
	}
	out, taken := map[int64][]int64{}, map[int64]bool{}
	pair := func(a, b int64) { out[a], taken[b] = append(out[a], b), true }
	for l, part := range links {
		if fromN[l.from] > 1 && toN[l.to] > 1 || (fromN[l.from] > 1 || toN[l.to] > 1) && part == 0 {
			continue
		}
		pair(l.from, l.to)
	}
	byID, order := map[int64]mediafiles.Item{}, map[int64]int{}
	for i, e := range to {
		byID[e.ID], order[e.ID] = e, i
	}
	another := func(a, b mediafiles.Item) bool { return anotherEpisode(b, []OldEpisode{asOld(a)}, to) }
	// each pairs every episode still open with the one pick gives it.
	each := func(pick func(e mediafiles.Item) (mediafiles.Item, bool)) {
		for _, e := range from {
			if out[e.ID] != nil {
				continue
			}
			if b, ok := pick(e); ok && !taken[b.ID] {
				pair(e.ID, b.ID)
			}
		}
	}
	number := func(e mediafiles.Item) (mediafiles.Item, bool) {
		r := mediafiles.RefOf(e)
		b, ok := there.number[[2]int{r.Season, r.Episode}]
		return b, ok
	}
	// elsewhere says a real name is one the other list has too, so the name
	// and not the number or the day tells which episode it is.
	elsewhere := func(e mediafiles.Item, in episodeIndex) bool {
		n := nameOf(e)
		return !reCountingName.MatchString(n) && len(in.name[n]) > 0
	}
	each(func(e mediafiles.Item) (mediafiles.Item, bool) {
		b, ok := byID[known[e.ID]]
		return b, ok && !another(e, b)
	})
	each(func(e mediafiles.Item) (mediafiles.Item, bool) {
		b, ok := number(e)
		return b, ok && nameOf(e) != "" && nameOf(e) == nameOf(b)
	})
	each(func(e mediafiles.Item) (mediafiles.Item, bool) {
		n := nameOf(e)
		if reCountingName.MatchString(n) || names[n] != 1 || namesTo[n] != 1 {
			return mediafiles.Item{}, false
		}
		return there.name[n][0], true
	})
	each(func(e mediafiles.Item) (mediafiles.Item, bool) {
		b, ok := number(e)
		return b, ok && airDay(e) != "" && airDay(e) == airDay(b)
	})
	alike := seasonsAlike(from, to)
	each(func(e mediafiles.Item) (mediafiles.Item, bool) {
		b, ok := number(e)
		return b, ok && alike[mediafiles.RefOf(e).Season] && !elsewhere(e, there) && !elsewhere(b, here)
	})
	only := func(eps []mediafiles.Item) (mediafiles.Item, bool) {
		eps = slices.DeleteFunc(slices.Clone(eps), func(e mediafiles.Item) bool { return mediafiles.RefOf(e).Season <= 0 })
		if len(eps) != 1 {
			return mediafiles.Item{}, false
		}
		return eps[0], true
	}
	each(func(e mediafiles.Item) (mediafiles.Item, bool) {
		a, okA := only(here.day[airDay(e)])
		b, okB := only(there.day[airDay(e)])
		return b, okA && okB && a.ID == e.ID && !elsewhere(e, there) && !elsewhere(b, here)
	})
	each(func(e mediafiles.Item) (mediafiles.Item, bool) {
		b, ok := number(e)
		return b, ok && !another(e, b)
	})
	for _, ids := range out {
		slices.SortFunc(ids, func(a, b int64) int { return cmp.Compare(order[a], order[b]) })
	}
	return out
}

func nameOf(e mediafiles.Item) string {
	if e.Name == nil {
		return ""
	}
	return plainName(*e.Name)
}

func nameCounts(eps []mediafiles.Item) map[string]int {
	out := map[string]int{}
	for _, e := range eps {
		out[nameOf(e)]++
	}
	return out
}

// seasonsAlike are the regular seasons both lists give the same episode
// numbers.
func seasonsAlike(a, b []mediafiles.Item) map[int]bool {
	numbers := func(eps []mediafiles.Item) map[int]map[int]bool {
		out := map[int]map[int]bool{}
		for _, e := range eps {
			r := mediafiles.RefOf(e)
			if r.Season <= 0 || e.DroppedAt != nil {
				continue
			}
			if out[r.Season] == nil {
				out[r.Season] = map[int]bool{}
			}
			out[r.Season][r.Episode] = true
		}
		return out
	}
	x, y, out := numbers(a), numbers(b), map[int]bool{}
	for season, eps := range x {
		out[season] = maps.Equal(eps, y[season])
	}
	return out
}

// NumbersDiffer says an old app's numbers name other episodes here: one of
// them is another episode's own number, or several name none at all. Numbers
// that can stand beside the ones here (planAliases) are no difference. today
// (YYYY-MM-DD) leaves out episodes still to air, which a source may not list.
func NumbersDiffer(eps []mediafiles.Item, old []OldEpisode, today string) bool {
	names := oldNames(old)
	index, owner := indexEpisodes(eps), numberOwners(eps)
	missing := 0
	for _, o := range old {
		if o.Season <= 0 || o.Number <= 0 || o.AirDate == "" || o.AirDate > today {
			continue
		}
		own, has := owner[[2]int{o.Season, o.Number}]
		id, _ := sameEpisode(o, index, names)
		switch {
		case has && (id != 0 && id != own.ID || id == 0 && anotherEpisode(own, []OldEpisode{o}, eps)):
			return true
		case !has && id == 0:
			missing++
		}
	}
	return missing > 2
}

// ListAgrees says a source's episodes are the old app's own list: most of its
// episodes have the same number and name there.
func ListAgrees(eps []mediafiles.Item, old []OldEpisode) bool {
	index, same := indexEpisodes(eps), 0
	for _, o := range old {
		if e, ok := index.number[[2]int{o.Season, o.Number}]; ok && nameOf(e) == plainName(o.Title) {
			same++
		}
	}
	return same*2 > len(old)
}

// oldNames is how many old episodes carry each name.
func oldNames(old []OldEpisode) map[string]int {
	names := map[string]int{}
	for _, o := range old {
		names[plainName(o.Title)]++
	}
	return names
}

// numberOwners is the episode each season and number names here; the numbers
// release names use win.
func numberOwners(eps []mediafiles.Item) map[[2]int]mediafiles.Item {
	owner := map[[2]int]mediafiles.Item{}
	for _, e := range eps {
		r := mediafiles.RefOf(e)
		owner[[2]int{r.Season, r.Episode}] = e
	}
	for _, e := range eps {
		s, n := mediafiles.RefOf(e).Named()
		owner[[2]int{s, n}] = e
	}
	return owner
}

// OldNumbersHere turns numbers an old app gives (off) into the stored season
// and episode of the same episodes here. all is the app's whole list. An
// episode that is several there is meant only when all of them are. A number
// whose episode is not found here counts as it stands, unless it names another
// episode here: open is how many of those there are.
func OldNumbersHere(eps []mediafiles.Item, all []OldEpisode, off [][2]int) (here [][2]int, open int) {
	names := oldNames(all)
	index, owner := indexEpisodes(eps), numberOwners(eps)
	listed, is := map[[2]int]OldEpisode{}, map[[2]int]int64{}
	parts := map[int64]int{} // how many old episodes each one here is
	for _, o := range all {
		key := [2]int{o.Season, o.Number}
		listed[key] = o
		if id, _ := sameEpisode(o, index, names); id != 0 {
			is[key] = id
			parts[id]++
		}
	}
	add := func(e mediafiles.Item) {
		r := mediafiles.RefOf(e)
		here = append(here, [2]int{r.Season, r.Episode})
	}
	byID := map[int64]mediafiles.Item{}
	for _, e := range eps {
		byID[e.ID] = e
	}
	hit := map[int64]int{}
	for _, key := range off {
		if id := is[key]; id != 0 {
			if hit[id]++; hit[id] == parts[id] {
				add(byID[id])
			}
			continue
		}
		e, ok := owner[key]
		if !ok {
			continue // an episode this source does not list
		}
		o, known := listed[key]
		if parts[e.ID] > 0 || known && anotherEpisode(e, []OldEpisode{o}, eps) {
			open++
			continue
		}
		add(e)
	}
	return here, open
}
