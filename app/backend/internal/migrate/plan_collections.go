package migrate

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// CollectionPlan is a movie collection to keep complete here, as Radarr's
// monitored collections are there.
type CollectionPlan struct {
	SourceID string `json:"source_id"` // tmdb:2344
	// Movies are the collection's movies in every Radarr read, whether or
	// not they come over.
	Movies []CollectionMovie `json:"movies,omitempty"`
}

// CollectionMovie is one movie Radarr has of a collection (TMDB "" when it
// has no id there).
type CollectionMovie struct {
	TMDB string `json:"tmdb,omitempty"`
	Name string `json:"name"`
}

// whereNote says where the Keep complete switch is.
const whereNote = "in Library › Movies, open Sort & filter, turn on Group by collection and Show missing movies, and switch from Posters to another view"

// inCollections lists every Radarr's movies by collection.
func inCollections(in []Input) map[int64][]CollectionMovie {
	out := map[int64][]CollectionMovie{}
	for _, x := range in {
		if x.Snap == nil {
			continue
		}
		for _, t := range x.Snap.Titles {
			if t.Collection > 0 {
				name := clip(t.Name, 80)
				if t.Year > 0 {
					name = fmt.Sprintf("%s (%d)", name, t.Year)
				}
				out[t.Collection] = append(out[t.Collection], CollectionMovie{TMDB: t.IDs["tmdb"], Name: name})
			}
		}
	}
	for id, ms := range out {
		slices.SortFunc(ms, func(a, b CollectionMovie) int {
			return cmp.Or(strings.Compare(a.TMDB, b.TMDB), strings.Compare(a.Name, b.Name))
		})
		out[id] = slices.CompactFunc(ms, func(a, b CollectionMovie) bool { return a.TMDB == b.TMDB && (a.TMDB != "" || a.Name == b.Name) })
	}
	return out
}

// collections plans Keep complete for each collection a Radarr monitors. It
// runs once every read is planned: the Never-add list and the collections
// here are shared by all of them.
func (b *builder) collections(in []Input) {
	b.cover("collections")
	b.app = Radarr
	why, own := b.exclusionsLeft(in), inCollections(in)
	var blocked []string
	for _, x := range in {
		if x.Snap == nil {
			continue
		}
		for i, c := range x.Snap.Collections {
			from, id := b.from("collections", i), "tmdb:"+strconv.FormatInt(c.TMDB, 10)
			switch {
			case why != "":
				b.p.Mapped = append(b.p.Mapped, from)
				if !slices.Contains(blocked, c.Name) {
					blocked = append(blocked, c.Name)
				}
			case c.TMDB <= 0:
				b.not(GroupCollections, from, c.Name, "it has no TMDB id, so Keep complete stays off; to turn it on yourself, "+whereNote)
			default:
				b.add(GroupCollections, Item{Key: "collection:" + id, Name: c.Name, From: from,
					Detail:     "Keep complete on: every day, released movies of it you don't have are added and searched for at once, with the folder and Quality Rules of its movie added last",
					Collection: &CollectionPlan{SourceID: id, Movies: own[c.TMDB]}})
			}
		}
	}
	if len(blocked) > 0 {
		names := strings.Join(blocked, ", ")
		b.not(GroupCollections, b.from("collections", -1), fmt.Sprintf("Movie collections (%d): %s", len(blocked), names), why)
	}
}

// exclusionsLeft says why a movie the owner excluded in a Radarr could be
// missing from the Never-add list after this import ("" when none can):
// Keep complete would download it.
func (b *builder) exclusionsLeft(in []Input) (why string) {
	for _, x := range in {
		if x.Snap == nil || x.Snap.Kind != Radarr {
			continue
		}
		if exclusionsUnread(x.Snap) || slices.Contains(x.Snap.Notes, "the backup has no ImportExclusions table; skipped") {
			return "Radarr's exclusions could not be read, so Keep complete could add a movie you excluded: read Radarr again; to turn it on yourself, or off if it is already on, " + whereNote
		}
		for _, e := range x.Snap.Exclusions {
			if b.skip[GroupNeverAdd] {
				why = "you left the Never-add list out, so Keep complete could add a movie you excluded: import again with it; to turn it on yourself, or off if it is already on, " + whereNote
			} else if !b.keys["never_add:movie:tmdb:"+clip(e.IDs["tmdb"], 60)] {
				why = "some Radarr exclusions did not come over, so Keep complete could add a movie you excluded: check the Never-add list; to turn it on yourself, or off if it is already on, " + whereNote
			}
		}
	}
	return why
}
