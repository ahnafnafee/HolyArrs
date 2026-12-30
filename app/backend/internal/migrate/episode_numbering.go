package migrate

import (
	"slices"
	"strconv"
)

// An older show app may number a show otherwise than the details source here
// does: a double-length episode it lists as two, an episode it keeps in a
// season the source has as a special. Its whole episode list is carried over
// (season, number, air day, name) so each episode here can also answer to
// the number the old app gave it (library.SetEpisodeAliases).

const (
	// maxNumberingPerShow is the most episodes kept for one show. A longer list
	// is a daily or news show, where no number is in doubt.
	maxNumberingPerShow = 3000
	// maxNumberingTotal is the most kept for all shows, so a big library does
	// not grow the snapshot without end.
	maxNumberingTotal = 150_000
)

// keepEpisodeRow is every row of Sonarr's per-show episode list with the
// fields the import reads; keepEpisode picks the ones it keeps files and
// off episodes from.
func keepEpisodeRow(m map[string]any) map[string]any {
	return pick(m, []string{"episodefileid", "airdate", "seasonnumber", "episodenumber", "title", "monitored"})
}

// numberingRows is a show's episode list as rows for the snapshot, or nil
// when it has none worth keeping. An episode with no air day, or no number,
// can not be told apart from another and is left out.
func numberingRows(rows []map[string]any, title int64) []map[string]any {
	var out []map[string]any
	for _, e := range rows {
		day := str(e["airdate"])
		if len(day) > 10 {
			day = day[:10]
		}
		if day == "" || num(e["episodenumber"]) <= 0 {
			continue
		}
		out = append(out, map[string]any{"titleid": title, "seasonnumber": e["seasonnumber"], "episodenumber": e["episodenumber"],
			"airdate": day, "title": str(e["title"])})
	}
	return out
}

// numberingKeeper collects the episode lists of all shows within the limits.
type numberingKeeper struct {
	rows []map[string]any
	left int // shows whose list was not kept
}

func (k *numberingKeeper) add(rows []map[string]any) {
	if len(rows) == 0 {
		return
	}
	if len(rows) > maxNumberingPerShow || len(k.rows)+len(rows) > maxNumberingTotal {
		k.left++
		return
	}
	k.rows = append(k.rows, rows...)
}

// note says how many shows have no list kept, "" when all do.
func (k *numberingKeeper) note() string {
	if k.left == 0 {
		return ""
	}
	return "the episode numbers of " + strconv.Itoa(k.left) + " shows were not kept (a very long list); their episodes answer only to the numbers here"
}

// addBySeries splits a backup's whole Episodes table by show and adds each.
func (k *numberingKeeper) addBySeries(rows []map[string]any) {
	by := map[int64][]map[string]any{}
	var order []int64
	for _, e := range rows {
		id := num(e["seriesid"])
		if id == 0 {
			continue
		}
		if _, ok := by[id]; !ok {
			order = append(order, id)
		}
		by[id] = append(by[id], e)
	}
	slices.Sort(order)
	for _, id := range order {
		k.add(numberingRows(by[id], id))
	}
}

// numberingByTitle groups the kept rows by the old app's show id.
func numberingByTitle(rows []map[string]any) map[int64][]OldEpisode {
	out := map[int64][]OldEpisode{}
	for _, m := range rows {
		id := num(m["titleid"])
		if id == 0 {
			continue
		}
		out[id] = append(out[id], OldEpisode{Season: smallInt(num(m["seasonnumber"])), Number: smallInt(num(m["episodenumber"])),
			AirDate: str(m["airdate"]), Title: str(m["title"])})
	}
	return out
}
