package migrate

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// place finds the Library folder (here) and the one folder in it that hold
// a title's old path.
func (b *builder) place(t Title) (lib, folder, why string) {
	op := oldPath(t.Path)
	if op == "" {
		return "", "", "its folder is not a full path"
	}
	best, kind := -1, libraryKind(b.app)
	for i, f := range b.folders {
		if !b.mine(f) || f.Kind != kind || !under(op, f.OldPath) || op == f.OldPath {
			continue
		}
		// The longest wins; for the same old folder, the one a rule for
		// this app alone placed.
		if best < 0 || len(f.OldPath) > len(b.folders[best].OldPath) || len(f.OldPath) == len(b.folders[best].OldPath) && f.app != "" {
			best = i
		}
	}
	if best < 0 {
		return b.outside(op)
	}
	f := b.folders[best]
	rest := strings.TrimPrefix(strings.TrimPrefix(op, f.OldPath), "/")
	if f.OldPath == "/" {
		rest = strings.TrimPrefix(op, "/")
	}
	if rest == "" || strings.Contains(rest, "/") || strings.HasPrefix(rest, ".") {
		return "", "", "its folder is not directly in its library folder"
	}
	return f.Path, rest, ""
}

// mine says a planned Library folder can hold the current read's titles:
// one for all apps, or one a rule for this app alone placed.
func (b *builder) mine(f FolderPlan) bool {
	return f.app == "" || f.app == b.addr
}

// maxOutsideFolders caps the Library folders one plan adds for titles
// outside every old root folder, so an odd read cannot add thousands.
const maxOutsideFolders = 50

// outside places a title whose folder is in none of the old app's root
// folders. The old apps keep each title's full path and use root folders
// only as the default for new titles, so a title can live anywhere. Its
// parent folder (through the path rules) becomes its Library folder: one
// already here of the same kind, or else one more folder this import
// brings, as if the old app had listed it as a root folder.
func (b *builder) outside(op string) (lib, folder, why string) {
	none := "its folder " + op + " is in none of the library folders read"
	kind, oldParent, name := libraryKind(b.app), path.Dir(op), path.Base(op)
	parent, ok := mapPathFor(b.rules, b.addr, oldParent)
	if kind == "" || !ok || driveRoot(oldParent) || driveRoot(parent) || name == "" || strings.HasPrefix(name, ".") {
		return "", "", none
	}
	// Library folders here: the same one of the same kind is used as it
	// is (the folder line below then says "already a Library folder").
	for _, l := range b.here {
		here := path.Clean(strings.ReplaceAll(l.Path, `\`, "/"))
		switch {
		case samePath(here, parent) && l.Kind == kind:
			parent = here
		case samePath(here, parent):
			return "", "", none + "; " + parent + " is a " + l.Kind + " Library folder here, not a " + kind + " one"
		case under(parent, here) || under(here, parent):
			return "", "", none + ", and its parent " + parent + " overlaps the Library folder " + here + " here; add a path rule to that folder and plan again"
		}
	}
	// Folders this import brings, from any app: one of another kind, or
	// one inside or around the parent, would overlap it.
	for _, f := range b.folders {
		if f.OldPath == oldParent && f.Kind == kind {
			return f.Path, name, ""
		}
		if under(f.OldPath, oldParent) || under(oldParent, f.OldPath) {
			return "", "", none + ", and its parent " + oldParent + " overlaps the " + f.Kind + " library folder " + f.OldPath + "; add a path rule and plan again"
		}
	}
	for _, q := range b.parents {
		if q != oldParent && under(oldParent, q) {
			return "", "", none + ", and its parent " + oldParent + " is inside " + q + ", which holds other titles; add a path rule and plan again"
		}
	}
	for _, r := range b.roots {
		if r.OldPath == oldParent && r.Kind == kind {
			// That app lists it as a root folder: its own line brings it.
			return parent, name, ""
		}
		if (under(r.OldPath, oldParent) || under(oldParent, r.OldPath)) && (r.OldPath != oldParent || r.Kind != kind) {
			return "", "", none + ", and its parent " + oldParent + " overlaps the " + r.Kind + " library folder " + r.OldPath + "; add a path rule and plan again"
		}
	}
	if b.outsideAdded >= maxOutsideFolders {
		return "", "", none + "; add a path rule and plan again"
	}
	b.outsideAdded++
	b.addFolder(oldParent, parent, kind, b.from("titles", -1), "holds titles outside "+string(b.app)+"'s root folders")
	return parent, name, ""
}

// outsideParents gathers the parent folders of an app's titles that are in
// none of its root folders, before any is placed, so where they nest the
// outer folder wins whatever order the titles come in.
func (b *builder) outsideParents(s *Snapshot) {
	b.parents = b.parents[:0]
	kind := libraryKind(s.Kind)
	for _, t := range s.Titles {
		op := oldPath(t.Path)
		if op == "" || slices.ContainsFunc(b.folders, func(f FolderPlan) bool { return b.mine(f) && f.Kind == kind && under(op, f.OldPath) && op != f.OldPath }) {
			continue
		}
		if q := path.Dir(op); !driveRoot(q) && !slices.Contains(b.parents, q) {
			b.parents = append(b.parents, q)
		}
	}
}

// driveRoot says p is a file system root ("/", "C:" or "C:/"), never a
// Library folder for titles found outside the root folders.
func driveRoot(p string) bool {
	p = strings.TrimSuffix(p, "/")
	return p == "" || len(p) == 2 && p[1] == ':'
}

// samePath compares two slash paths, ignoring case for Windows drive paths.
func samePath(a, b string) bool {
	if len(a) >= 2 && a[1] == ':' {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// releaseGates are Radarr's release stages (words or the backup's numbers)
// as Release gate choices.
var releaseGates = map[string]string{"tba": "announced", "0": "announced", "announced": "announced", "1": "announced",
	"incinemas": "in_cinemas", "2": "in_cinemas", "released": "released", "3": "released"}

// showOrders are Sonarr's series types (words or the backup's numbers) as
// episode orders, as the old-app API adds them (arrapi episodeOrder).
var showOrders = map[string]string{"standard": library.OrderAired, "0": library.OrderAired, "daily": library.OrderDaily, "1": library.OrderDaily,
	"anime": library.OrderAbsolute, "2": library.OrderAbsolute}

// newSeasonChoices are Sonarr's choices for seasons it has not seen yet
// (words or the backup's numbers).
var newSeasonChoices = map[string]string{"all": "all", "0": "all", "none": "none", "1": "none"}

// showSettings sets a Sonarr show's episode order and new seasons choice
// from its series type and new items choice; an unknown value is not moved
// and the show takes this server's default. It returns the plan detail's note.
func (b *builder) showSettings(tp *TitlePlan, extra map[string]any, from, name string) string {
	for _, f := range []struct {
		key  string
		in   map[string]string
		into *string
	}{{"show_type", showOrders, &tp.EpisodeOrder}, {"new_seasons", newSeasonChoices, &tp.NewSeasons}} {
		if v := str(anyKey(extra, f.key)); v != "" {
			if c, ok := f.in[strings.ToLower(v)]; ok {
				*f.into = c
			} else {
				b.not(GroupTitles, from+"."+f.key, clip(name, 140)+": "+f.key+" "+clip(v, 40), "unknown value "+clip(v, 40)+"; the show takes this server's default")
			}
		}
	}
	if v := anyKey(extra, "season_folder"); v != nil {
		tp.SeasonFolders = mediafiles.SeasonFoldersOff
		if boolean(v) {
			tp.SeasonFolders = mediafiles.SeasonFoldersOn
		}
	}
	note := ""
	if tp.EpisodeOrder == library.OrderAbsolute || tp.EpisodeOrder == library.OrderDaily {
		note += "; episode order: " + tp.EpisodeOrder
	}
	if tp.NewSeasons == "none" {
		note += "; new seasons: none"
	}
	return note
}

// gateWords say a Release gate choice in the plan's details.
var gateWords = map[string]string{"announced": "announced", "in_cinemas": "in cinemas", "released": "released", "": "this server's default"}

// titleCopy is where a planned title's copy came from: its read, and
// whether its profile aims for 2160p.
type titleCopy struct {
	snap  int64
	fourK bool
	idx   int    // the title's place in the titles group
	addr  string // the app's address ("" for a backup)
}

// unplacedCopy is a movie copy that could not be placed, kept so a copy of
// the same movie that a later read of the other kind of Radarr places can
// carry it as its 4K copy. note is its own not-moved line: another app's
// lines can have the same from.
type unplacedCopy struct {
	tp    *TitlePlan
	from  string
	snap  int64
	fourK bool
	addr  string
	note  NotMoved
}

// carryUnplacedFourK gives the movie just planned at idx the 4K copy of it
// that an earlier read could not place, as mergeFourK does when the 4K
// read comes second: the copy rides along with its reason instead of a
// not-moved line, so the main copy still keeps its own app's file. An
// unplaced 1080p copy keeps its not-placed line, as before.
func (b *builder) carryUnplacedFourK(key string, idx int, fourK bool) {
	u, ok := b.unplaced[key]
	if !ok || !u.fourK || fourK || u.snap == b.snapID || u.addr != "" && u.addr == b.addr {
		return
	}
	it := &b.items[GroupTitles].Items[idx]
	if it.Title == nil || it.Title.FourK != nil {
		return
	}
	fk := fourKPlanOf(it.Title, u.tp, u.from)
	it.Title.FourK = fk
	it.Detail += fourKNote(fk)
	b.p.Mapped = append(b.p.Mapped, u.from)
	if i := slices.Index(b.p.NotMoved, u.note); i >= 0 {
		b.p.NotMoved = slices.Delete(b.p.NotMoved, i, i+1)
	}
	delete(b.unplaced, key)
}

// titleDetail says where a title's folder is, its Keep up to date choice
// and its Release gate, for the plan's line.
func titleDetail(tp *TitlePlan, monitored bool, gateNote string) string {
	d := "uses the folder " + path.Join(tp.Library, tp.Folder) + " where it is"
	if !monitored {
		d += "; Keep up to date off"
	}
	return d + gateNote
}

// fourKPlanOf takes a movie copy's plan as the 4K copy of a merged title
// whose main copy is main. A 4K copy in the main copy's own folder (one
// folder holding both apps' files), or in a folder whose name a Version
// cannot keep, is not placed: the real run could not add it.
func fourKPlanOf(main, tp *TitlePlan, from string) *FourKPlan {
	fk := &FourKPlan{Library: tp.Library, Folder: tp.Folder, Preset: tp.Preset, KeepUpToDate: tp.KeepUpToDate,
		SeasonsOff: tp.SeasonsOff, EpisodesOff: tp.EpisodesOff,
		Qualities: tp.Qualities, Releases: tp.Releases, OldEpisodes: tp.OldEpisodes, File: tp.File, Unresolved: tp.Unresolved, From: from, app: tp.app, oldRoot: tp.oldRoot, seasonsOn: tp.seasonsOn, numbering: tp.numbering}
	switch {
	case fk.Unresolved != "":
	case main.Unresolved == "" && main.Folder != "" && main.Library == fk.Library && foldName(main.Folder) == foldName(fk.Folder):
		fk.Unresolved = "it shares the folder " + path.Join(main.Library, main.Folder) + " with the main copy, and a 4K Version needs a folder of its own; put its 4K file in a folder of its own, then add it as a 4K Version on the title page"
	case !library.ExistingVersionFolderOK(fk.Folder):
		fk.Unresolved = "its folder name " + strconv.Quote(fk.Folder) + " cannot be a Version's folder"
	}
	return fk
}

// fourKNote says where a merged movie's 4K copy goes, for the title's line.
func fourKNote(fk *FourKPlan) string {
	if fk.Unresolved != "" {
		return "; its 4K copy is not placed: " + fk.Unresolved
	}
	return "; its 4K copy uses the folder " + path.Join(fk.Library, fk.Folder) + " where it is"
}

// mergeFourK folds a second Radarr's copy of an already planned movie into
// one title: when exactly one copy's profile aims for 2160p and the copies
// come from different reads, the other copy stays the main title and the
// 4K copy becomes its FourK plan. It says whether it merged; any other
// duplicate keeps the "imported once" line.
func (b *builder) mergeFourK(key string, tp *TitlePlan, from string, t Title, gateNote string, gated *int) bool {
	newFourK := b.fourK[b.presetKey(b.app, t.ProfileID)]
	src, ok := b.titleSrc[key]
	// Two reads of one app at one address are not two apps.
	if !ok || src.snap == b.snapID || src.fourK == newFourK || src.addr != "" && src.addr == b.addr {
		return false
	}
	items := b.items[GroupTitles].Items
	if src.idx < 0 || src.idx >= len(items) || items[src.idx].Key != key {
		return false
	}
	it := &items[src.idx]
	if it.Title == nil || it.Title.FourK != nil {
		return false
	}
	if newFourK {
		// The 4K read came second: the planned title keeps its place.
		fk := fourKPlanOf(it.Title, tp, from)
		it.Title.FourK = fk
		b.p.Mapped = append(b.p.Mapped, from)
		it.Detail += fourKNote(fk)
		return true
	}
	// The 4K read came first: this copy becomes the title. An unplaced
	// copy keeps today's not-placed line instead.
	if tp.Unresolved != "" {
		return false
	}
	fk := fourKPlanOf(tp, it.Title, it.From)
	tp.FourK = fk
	b.p.Mapped = append(b.p.Mapped, it.From)
	name := clip(t.Name, maxName)
	if t.Year > 0 {
		name = fmt.Sprintf("%s (%d)", name, t.Year)
	}
	// The earlier read counted its own title already; only this read's
	// count changes.
	if tp.GateDelayDays != nil {
		*gated++
	}
	it.Name, it.From, it.Title = name, from, tp
	it.Detail = titleDetail(tp, t.Monitored, gateNote) + fourKNote(fk)
	b.titleSrc[key] = titleCopy{snap: b.snapID, idx: src.idx, addr: b.addr}
	return true
}

// titlePlaces lists where a planned title's copies are, as Library folder
// and folder pairs: its own, and its 4K copy's when a second app's 4K copy
// merged into it. A 4K app's folder can hold only such merged copies.
func titlePlaces(t *TitlePlan) [][2]string {
	var out [][2]string
	if t == nil {
		return nil
	}
	if t.Folder != "" {
		out = append(out, [2]string{t.Library, t.Folder})
	}
	if t.FourK != nil && t.FourK.Folder != "" {
		out = append(out, [2]string{t.FourK.Library, t.FourK.Folder})
	}
	return out
}

// fourKClashes leaves out a merged movie's 4K copy whose folder another
// planned title also uses, as its own folder or as its 4K copy's: adding
// a Version refuses a folder that is taken, so the real run could not add
// it, whatever order the titles come in. Folders match without regard to
// case, as that check does. Titles' own folders are never changed.
func (b *builder) fourKClashes() {
	g := b.items[GroupTitles]
	if g == nil {
		return
	}
	key := func(lib, folder string) string { return lib + "\x00" + foldName(folder) }
	users := map[string][]int{}
	for i, it := range g.Items {
		t := it.Title
		if t == nil {
			continue
		}
		if t.Folder != "" && t.Unresolved == "" {
			users[key(t.Library, t.Folder)] = append(users[key(t.Library, t.Folder)], i)
		}
		if fk := t.FourK; fk != nil && fk.Folder != "" && fk.Unresolved == "" {
			users[key(fk.Library, fk.Folder)] = append(users[key(fk.Library, fk.Folder)], i)
		}
	}
	for i := range g.Items {
		it := &g.Items[i]
		if it.Title == nil || it.Title.FourK == nil || it.Title.FourK.Unresolved != "" || it.Title.FourK.Folder == "" {
			continue
		}
		fk := it.Title.FourK
		for _, j := range users[key(fk.Library, fk.Folder)] {
			if j != i {
				before := fourKNote(fk)
				fk.Unresolved = "its folder " + path.Join(fk.Library, fk.Folder) + " is also used by " + g.Items[j].Name
				it.Detail = strings.Replace(it.Detail, before, fourKNote(fk), 1)
				break
			}
		}
	}
}

// dropUnmergedFiles keeps a title's recorded file name in the plan only
// for a merged movie, the one place the run uses it, so an ordinary
// title's plan, and the hash an approved import was checked against, stay
// as they were.
func (b *builder) dropUnmergedFiles() {
	if g := b.items[GroupTitles]; g != nil {
		for i := range g.Items {
			if t := g.Items[i].Title; t != nil && t.FourK == nil {
				t.File = ""
			}
		}
	}
}

// foldName lowers a folder name as SQLite's lower() does, letters A to Z
// only: the way adding a Version compares folders, so the plan and the dry
// run match the real run (on Linux "Ä" and "ä" are two folders).
func foldName(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}

func isDigits(s string) bool {
	if s == "" || s == "0" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
