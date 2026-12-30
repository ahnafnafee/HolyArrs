package library

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// planRows holds the Versions, Library folders, Slot items, and per-plan
// filesystem lookup caches a rename plan reads, so each is read once for the
// whole plan instead of once per file.
type planRows struct {
	versions        map[int64]mediafiles.Version
	versionsByTitle map[int64][]mediafiles.Version
	folders         map[int64]mediafiles.LibraryFolder
	slotItems       map[int64]mediafiles.Item
	rootOK          map[string]bool
	inside          map[string]bool
	dirs            map[string]*dirIndex
	liveFolders     map[int64]map[string][]int64 // nil until a movie would move
	fileIDs         []int64
	ofOthers        map[int64]bool // nil until a file would get a new name
}

func (r *planRows) statRootOK(root string) bool {
	if r.rootOK == nil {
		r.rootOK = map[string]bool{}
	}
	if ok, seen := r.rootOK[root]; seen {
		return ok
	}
	_, err := os.Stat(root)
	ok := err == nil
	r.rootOK[root] = ok
	return ok
}

// insideReal is importer.InsideReal, remembered for the plan. A plain folder,
// or one not there yet, is inside when its parent is: that saves resolving the
// whole Library path again for every title. Anything else is checked in full.
func (r *planRows) insideReal(root, dir string) bool {
	if r.inside == nil {
		r.inside = map[string]bool{}
	}
	key := root + "\x00" + dir
	if ok, seen := r.inside[key]; seen {
		return ok
	}
	ok := false
	if strings.HasPrefix(dir, filepath.Clean(root)+string(filepath.Separator)) {
		fi, err := os.Lstat(dir)
		ok = (err == nil && fi.IsDir() || errors.Is(err, fs.ErrNotExist)) && r.insideReal(root, filepath.Dir(dir))
	}
	ok = ok || importer.InsideReal(root, dir)
	r.inside[key] = ok
	return ok
}

// readDir lists the entries of dir that may belong to the video named
// base: those whose name starts with base and a dot, in any case. Each
// folder is read and indexed once per plan, so a folder of many videos is
// not scanned again for each of them. Names outside ASCII get every entry,
// as case folding there is not a plain lower-casing.
func (r *planRows) readDir(dir, base string) ([]os.DirEntry, bool) {
	d := r.index(dir)
	if d == nil {
		return nil, false
	}
	return d.startingWith(base + "."), true
}

// index reads a folder once per plan; nil when it cannot be read.
func (r *planRows) index(dir string) *dirIndex {
	if r.dirs == nil {
		r.dirs = map[string]*dirIndex{}
	}
	d, seen := r.dirs[dir]
	if !seen {
		if ents, err := os.ReadDir(dir); err == nil {
			d = newDirIndex(ents)
		}
		r.dirs[dir] = d
	}
	return d
}

// liveFolderIndex reads every live Version's folder once: Library folder ->
// lowercase folder -> Version ids.
func liveFolderIndex(ctx context.Context, db Reader) (map[int64]map[string][]int64, error) {
	uses, err := mediafiles.LiveVersionFolders(ctx, db)
	if err != nil {
		return nil, err
	}
	out := map[int64]map[string][]int64{}
	for _, u := range uses {
		if out[u.LibraryFolderID] == nil {
			out[u.LibraryFolderID] = map[string][]int64{}
		}
		k := strings.ToLower(u.Folder)
		out[u.LibraryFolderID][k] = append(out[u.LibraryFolderID][k], u.VersionID)
	}
	return out, nil
}

// folderUsedByOther says whether another live Version already holds folder in
// the Library folder lf, in any case. The index is read at the first movie
// that would move, so a plan that moves none never reads it.
func (r *planRows) folderUsedByOther(ctx context.Context, db Reader, lf, version int64, folder string) (bool, error) {
	if r.liveFolders == nil {
		var err error
		if r.liveFolders, err = liveFolderIndex(ctx, db); err != nil {
			return false, err
		}
	}
	for _, id := range r.liveFolders[lf][strings.ToLower(folder)] {
		if id != version {
			return true, nil
		}
	}
	return false, nil
}

// ownedElsewhere is the plan's ownedElsewhere: one read for all its files, at
// the first that would get a new name.
func (r *planRows) ownedElsewhere(ctx context.Context, db Reader, lf mediafiles.LibraryFolder, f mediafiles.File) (bool, error) {
	if r.ofOthers == nil {
		var err error
		if r.ofOthers, err = mediafiles.FilesOfOthers(ctx, db, r.fileIDs); err != nil {
			return false, err
		}
	}
	exact, owned := r.ofOthers[f.ID]
	return owned && (exact || FoldsCase(lf.Path)), nil
}

// dirIndex is a folder's entries with their lower-case names in order.
type dirIndex struct {
	ents  []os.DirEntry // name order, as read
	order []int         // ents indexes by lower-case name
	lower []string      // lower-case names, by ents index
	ascii bool
}

func newDirIndex(ents []os.DirEntry) *dirIndex {
	d := &dirIndex{ents: ents, order: make([]int, len(ents)), lower: make([]string, len(ents)), ascii: true}
	for i, e := range ents {
		d.order[i], d.lower[i] = i, strings.ToLower(e.Name())
		d.ascii = d.ascii && isASCII(e.Name())
	}
	sort.Slice(d.order, func(a, b int) bool { return d.lower[d.order[a]] < d.lower[d.order[b]] })
	return d
}

// entry checks name in the cached folder listing. ok is false when the
// listing or name is non-ASCII, so callers fall back to the filesystem for
// Unicode case folding.
func (d *dirIndex) entry(name string) (exact os.DirEntry, anyCase bool, ok bool) {
	if !d.ascii || !isASCII(name) {
		return nil, false, false
	}
	p := strings.ToLower(name)
	i := sort.Search(len(d.order), func(i int) bool { return d.lower[d.order[i]] >= p })
	for ; i < len(d.order) && d.lower[d.order[i]] == p; i++ {
		anyCase = true
		e := d.ents[d.order[i]]
		if e.Name() == name {
			return e, true, true
		}
	}
	return nil, anyCase, true
}

// checkRenamePaths checks that fromRel exists inside root and toRel does not
// name a different file, reusing cached folder listings when safe and falling
// back to os.Stat for unreadable folders, non-ASCII names, symlinks, or
// matching target names. os.Stat follows links on purpose: a Library file may
// be a link into a streaming mount, which os.Root refuses.
func (r *planRows) checkRenamePaths(root, fromRel, toRel string) string {
	fromAbs := filepath.Join(root, filepath.FromSlash(fromRel))
	toAbs := filepath.Join(root, filepath.FromSlash(toRel))
	fromExists := false
	if d := r.index(filepath.Dir(fromAbs)); d != nil {
		if e, anyCase, ok := d.entry(filepath.Base(fromAbs)); ok {
			switch {
			case !anyCase:
				return "the file is not on disk"
			case e != nil && e.Type()&os.ModeSymlink == 0:
				fromExists = true
			}
		}
	}
	targetKnownAbsent := false
	if d := r.index(filepath.Dir(toAbs)); d != nil {
		if _, anyCase, ok := d.entry(filepath.Base(toAbs)); ok && !anyCase {
			targetKnownAbsent = true
		}
	}
	if fromExists && targetKnownAbsent {
		return ""
	}
	self, err := os.Stat(fromAbs)
	if err != nil {
		return "the file is not on disk"
	}
	if targetKnownAbsent {
		return ""
	}
	if other, err := os.Stat(toAbs); err == nil && !os.SameFile(self, other) {
		return "a file named " + path.Base(toRel) + " is already there"
	}
	return ""
}

// startingWith is the entries whose name starts with prefix in any case,
// in name order.
func (d *dirIndex) startingWith(prefix string) []os.DirEntry {
	if !d.ascii || !isASCII(prefix) {
		return d.ents
	}
	p := strings.ToLower(prefix)
	i := sort.Search(len(d.order), func(i int) bool { return d.lower[d.order[i]] >= p })
	var hit []int
	for ; i < len(d.order) && strings.HasPrefix(d.lower[d.order[i]], p); i++ {
		hit = append(hit, d.order[i])
	}
	sort.Ints(hit)
	out := make([]os.DirEntry, len(hit))
	for j, k := range hit {
		out[j] = d.ents[k]
	}
	return out
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// mainFiles reads the main Files of the Titles in one go, by Title, in id
// order, with their Versions, every Library folder, and the Items of their
// Slots (for shows and music).
func mainFiles(ctx context.Context, db Reader, titles []mediafiles.Title) (map[int64][]mediafiles.File, *planRows, error) {
	rows := &planRows{
		versions:        map[int64]mediafiles.Version{},
		versionsByTitle: map[int64][]mediafiles.Version{},
		folders:         map[int64]mediafiles.LibraryFolder{},
		rootOK:          map[string]bool{},
		inside:          map[string]bool{},
	}
	ids := make([]int64, len(titles))
	kindByID := make(map[int64]string, len(titles))
	for i, t := range titles {
		ids[i] = t.ID
		kindByID[t.ID] = t.Kind
	}
	vs, lfs, files, err := mediafiles.MainFilesOf(ctx, db, ids)
	if err != nil {
		return nil, rows, err
	}
	for _, v := range vs {
		rows.versions[v.ID] = v
		rows.versionsByTitle[v.TitleID] = append(rows.versionsByTitle[v.TitleID], v)
	}
	for _, list := range rows.versionsByTitle {
		sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	}
	for _, lf := range lfs {
		rows.folders[lf.ID] = lf
	}
	out := map[int64][]mediafiles.File{}
	seenSlot := map[int64]bool{}
	var slotIDs []int64
	for _, f := range files {
		rows.fileIDs = append(rows.fileIDs, f.ID)
		tid := rows.versions[f.VersionID].TitleID
		out[tid] = append(out[tid], f)
		if k := kindByID[tid]; k == "show" || k == "artist" {
			for _, sid := range f.SlotIDs {
				if !seenSlot[sid] {
					seenSlot[sid] = true
					slotIDs = append(slotIDs, sid)
				}
			}
		}
	}
	rows.slotItems, err = mediafiles.SlotItemsOf(ctx, db, slotIDs)
	if err != nil {
		return nil, rows, err
	}
	return out, rows, nil
}
