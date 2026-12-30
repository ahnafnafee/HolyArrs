package sources

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Listings that cannot be what they say. In December 2026 a hacked EZTV led
// thousands of episodes to a ZIP of Windows programs (#3317).

// fakeRule is the reason's rule on every listing refused here. A stored
// Release with it keeps its info hash refused (hashesKept).
const fakeRule = "fake_listing"

const (
	// sharedHashNames is how many unrelated names one torrent may not have.
	// Two can be one thing under its translated title.
	sharedHashNames = 3
	// A ZIP named after each episode differs by a few bytes from the next.
	// Of 2,514 real EZTV listings never more than 2 were within 16 KB. Below
	// fakeMinSize songs are close by chance.
	sameSizeSpan  = 256
	sameSizeNames = 5
	fakeMinSize   = mediafiles.MinVideo
)

// refuseFake refuses torrents whose listing cannot be true: a magnet that
// names a program or an archive, many unrelated releases of nearly one size in
// an answer (markSameSize), or one info hash under unrelated names, now or in
// an earlier search. A person can still pick one.
func (s *Searcher) refuseFake(ctx context.Context, ti mediafiles.Title, all []found, vs []mediafiles.Verdict) {
	byHash := map[string][]int{}
	why := make([]string, len(vs))
	for i := range vs {
		it := all[i].item
		if it.Protocol != "torrent" {
			continue
		}
		why[i] = cmp.Or(it.Fake, noMedia(it.magnetName(), ti.Kind))
		if h := strings.ToLower(listingHash(it.InfoHash, it.Link)); h != "" {
			byHash[h] = append(byHash[h], i)
		}
	}
	kept := s.hashesKept(ctx, byHash)
	var own map[string]bool
	if ti.Kind != "artist" { // an album's name starts with the artist's
		own = ownNames(ti)
	}
	for h, idx := range byHash {
		listed := kept[h].names
		for _, i := range idx {
			listed = append(append(listed, all[i].item.Title), all[i].sameHash...)
		}
		slices.Sort(listed)
		var names []listedName
		if listed = slices.Compact(listed); len(listed) >= sharedHashNames {
			for _, n := range listed {
				names = append(names, readListed(n, own))
			}
		}
		shared := ""
		if apart := unrelated(names, sharedHashNames); len(apart) == sharedHashNames {
			shared = fmt.Sprintf("this torrent is also listed under unrelated names, such as %q", otherThan(apart, all[idx[0]].item.Title))
		}
		for _, i := range idx {
			// Another Title's release is left for that Title's own search: only
			// there are its other names known.
			if vs[i].Passed || len(vs[i].SlotIDs) > 0 {
				why[i] = cmp.Or(why[i], shared)
			}
			// Said again by every search, or judging it anew would forget it.
			if kept[h].fake {
				why[i] = cmp.Or(why[i], "this torrent was already refused as a fake listing")
			}
		}
	}
	for i, w := range why {
		if w == "" {
			continue
		}
		if vs[i].Passed {
			vs[i].Passed, vs[i].Outcome, vs[i].HoldUntil = false, "refused", nil
		}
		vs[i].Reasons = append(vs[i].Reasons, mediafiles.Reason{Step: "hard", Rule: fakeRule, Effect: "fail", Detail: w})
	}
}

// heldFake says the Release a Slot waits on turned out to be a fake listing
// during the wait.
func (s *Searcher) heldFake(ctx context.Context, slotID, releaseID int64) bool {
	f, ok := s.storedFound(ctx, releaseID, false)
	c, err := s.loadSlot(ctx, slotID)
	if !ok || err != nil || f.item.Fake != "" { // refused before: a person chose it all the same
		return false
	}
	vs := []mediafiles.Verdict{{Passed: true}}
	s.refuseFake(ctx, c.ti, []found{f}, vs)
	return !vs[0].Passed
}

// markSameSize marks the torrents of one Source's answer that lie within a few
// bytes of each other under unrelated names. The whole answer is looked at,
// before known releases are left out. Sizes that are all the same are not
// counted: sites round them, or make one up when they have none.
func markSameSize(items []Item) []Item {
	var at []int
	for i, it := range items {
		if it.Protocol == "torrent" && it.Size >= fakeMinSize {
			at = append(at, i)
		}
	}
	slices.SortFunc(at, func(a, b int) int { return cmp.Compare(items[a].Size, items[b].Size) })
	read := map[int]listedName{} // each name is read once
	for from, to := 0, 0; from < len(at); from++ {
		for to < len(at) && items[at[to]].Size-items[at[from]].Size < sameSizeSpan {
			to++
		}
		near := at[from:to]
		if len(near) < sameSizeNames || items[near[0]].Size == items[near[len(near)-1]].Size {
			continue
		}
		names := make([]listedName, 0, 50) // enough to tell, however long the answer
		for _, i := range near[:min(len(near), cap(names))] {
			if _, ok := read[i]; !ok {
				read[i] = readListed(items[i].Title, nil)
			}
			names = append(names, read[i])
		}
		if apart := unrelated(names, sameSizeNames); len(apart) == sameSizeNames {
			for _, i := range near {
				if items[i].Fake == "" {
					items[i].Fake = fmt.Sprintf("its indexer lists unrelated releases at nearly the same size, such as %q", otherThan(apart, items[i].Title))
				}
			}
		}
	}
	return items
}

// knownFakes looks at the feed items whose name was refused before as a fake
// listing. The same torrent stays refused, though the others that gave it away
// may have left the feed. Another torrent of that name is a new Release: judged
// as the stored one it would be sent with the fake's link.
func (s *Searcher) knownFakes(ctx context.Context, all []found) {
	for i, f := range all {
		if f.relID == 0 {
			continue
		}
		var rel domain.Release
		if err := database.Get(ctx, s.Store.Read(), "releases", f.relID, &rel); err != nil {
			continue
		}
		why, hash := fakeBefore(rel), ""
		if rel.InfoHash != nil {
			hash = *rel.InfoHash
		}
		switch {
		case why == "":
		case f.item.InfoHash == hash && f.item.Size == rel.Size:
			all[i].item.Fake = cmp.Or(f.item.Fake, why)
		default:
			all[i].relID = 0
		}
	}
}

// fakeBefore is why a stored Release was refused as a fake listing, "" when it
// was not. Judged again from the store, there is no answer to compare it with.
func fakeBefore(rel domain.Release) string {
	reasons, _ := rel.Verdict["reasons"].([]any)
	for _, x := range reasons {
		if r, _ := x.(map[string]any); r["rule"] == fakeRule {
			why, _ := r["detail"].(string)
			return why
		}
	}
	return ""
}

// magnetName is the name a magnet link gives, without the site's own name in
// brackets after it; "" when link is no magnet.
func magnetName(link string) string {
	if len(link) < len("magnet:?") || !strings.EqualFold(link[:len("magnet:?")], "magnet:?") {
		return ""
	}
	q, _ := url.ParseQuery(link[len("magnet:?"):])
	name := strings.TrimSpace(q.Get("dn"))
	if i := strings.LastIndexByte(name, '['); i > 0 && strings.HasSuffix(name, "]") {
		name = strings.TrimSpace(name[:i])
	}
	return name
}

func (it Item) magnetName() string { return cmp.Or(it.MagnetName, magnetName(it.Link)) }

// alsoFake gives a listing what another listing of the same torrent shows.
func (it *Item) alsoFake(o Item) {
	it.Fake = cmp.Or(it.Fake, o.Fake)
	if n := o.magnetName(); noMedia(it.magnetName(), "") == "" && noMedia(n, "") != "" {
		it.MagnetName = n
	}
}

// noMedia says a magnet's name is a program, or for a movie or a show an
// archive. ".com" is left out: names end in a site's address.
func noMedia(name, kind string) string {
	ext := strings.ToLower(path.Ext(name))
	archive, _ := importer.ArchiveKind(name)
	packed := kind != "artist" && (archive != "" || ext == ".rar")
	if !packed && !slices.Contains([]string{".exe", ".scr", ".msi", ".bat", ".cmd", ".lnk", ".js", ".vbs", ".ps1"}, ext) {
		return ""
	}
	return fmt.Sprintf("its magnet link leads to %q, not to media", name)
}

// ownNames are the names of a Title, as compared: its release under another of
// them is the same thing.
func ownNames(ti mediafiles.Title) map[string]bool {
	out := map[string]bool{releasename.CleanName(ti.SearchName()): true}
	for _, a := range ti.SearchAliases() {
		out[releasename.CleanName(a)] = true
	}
	delete(out, "")
	return out
}

// listedName is a release name as compared.
type listedName struct {
	name  string
	title string // "" when it names none
	show  releasename.ShowNumbers
}

func readListed(name string, own map[string]bool) listedName {
	p := releasename.Parse(name, releasename.Hints{})
	o := listedName{name: name, title: releasename.CleanName(p.Title.Value)}
	for n := range own {
		if o.title == n || strings.Contains(n, " ") && strings.Contains(" "+o.title+" ", " "+n+" ") {
			o.title = "\x00"
			break
		}
	}
	if p.Show != nil {
		o.show = *p.Show
	}
	return o
}

// unrelated picks up to most names of which no two can be the same content.
// The widest come first, so a season pack also listed as its episodes is one.
// It sorts the list it is given.
func unrelated(list []listedName, most int) []string {
	single := func(o listedName) int {
		return min(1, len(o.show.Episodes)+len(o.show.Absolute)+len(o.show.AirDate))
	}
	slices.SortStableFunc(list, func(a, b listedName) int {
		return cmp.Or(cmp.Compare(single(a), single(b)), cmp.Compare(len(b.show.Seasons), len(a.show.Seasons)), cmp.Compare(len(b.show.Episodes), len(a.show.Episodes)))
	})
	var apart []listedName
	for _, o := range list {
		if o.title != "" && len(apart) < most && !slices.ContainsFunc(apart, func(p listedName) bool {
			return sameTitle(o.title, p.title) && sameNumbers(o.show, p.show)
		}) {
			apart = append(apart, o)
		}
	}
	out := make([]string, len(apart))
	for i, o := range apart {
		out[i] = o.name
	}
	return out
}

// sameTitle says one name holds the other whole, as "Original / Translated" does.
func sameTitle(a, b string) bool {
	a, b = " "+a+" ", " "+b+" "
	return strings.Contains(a, b) || strings.Contains(b, a)
}

// sameNumbers says no number both names give rules out the same content.
func sameNumbers(a, b releasename.ShowNumbers) bool {
	meet := func(m, n []int) bool {
		return len(m) == 0 || len(n) == 0 || slices.ContainsFunc(m, func(v int) bool { return slices.Contains(n, v) })
	}
	return meet(a.Seasons, b.Seasons) && meet(a.Episodes, b.Episodes) && meet(a.Absolute, b.Absolute) &&
		(a.AirDate == "" || b.AirDate == "" || a.AirDate == b.AirDate)
}

// otherThan is the first name that is not this one.
func otherThan(names []string, this string) string {
	for _, n := range names {
		if n != this {
			return n
		}
	}
	return this
}
