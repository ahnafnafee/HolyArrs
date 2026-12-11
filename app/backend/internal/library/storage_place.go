package library

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// PendingDownload is a download still on its way into a Library folder.
type PendingDownload struct {
	// Size is what the download brings in all, 0 when not known yet.
	Size int64
	// Left is what it still has to fetch.
	Left int64
	// SavePath is where the Downloader saves it, as HolyArrs sees it.
	SavePath string
}

// PendingDownloads reads the downloads with the given ids that are still
// running; ids it does not know are left out.
type PendingDownloads func(ctx context.Context, ids []int64) map[int64]PendingDownload

var pendingDownloads atomic.Pointer[PendingDownloads]

// SetPendingDownloads hands the library the reader of running downloads
// (the downloads module sits above it), so a storage group counts the space
// those downloads will take once imported. Nil counts none.
func SetPendingDownloads(f PendingDownloads) {
	if f == nil {
		pendingDownloads.Store(nil)
		return
	}
	pendingDownloads.Store(&f)
}

// Seams for the tests: the disk checks and the read of running downloads.
var (
	placeCheck            = CheckUse
	placeDiskSize         = importer.DiskSize
	placeDiskID           = importer.DiskID
	activeDownloadFolders = mediafiles.ActiveDownloadFolders
)

// placeMu lets one new title at a time pick its folder, and guards turns.
var placeMu sync.Mutex

// turns holds, by group and kind, the round robin picks of adds whose title
// is not made yet. The next add goes on from the newest of them, so two adds
// at once never take the same turn. A pick is saved only when its title is
// made (KeepTurn) and dropped when the add fails (DropTurn), so a failed add
// moves nothing on. Each pick has a number: a title made after a newer pick
// was saved does not take the turn back, and letting go of a pick never lets
// go of another add's pick of the same folder.
var turns = map[turnKey]*turnLine{}

type turnKey struct {
	group int64
	kind  string
}

type turnLine struct {
	last    int64           // the number of the newest pick
	saved   int64           // the number of the newest pick saved
	pending map[int64]int64 // pick number -> folder, of adds not done yet
}

// next is the folder the next round robin pick goes on from: the newest pick
// of an add not done yet when it is newer than the saved one, else saved.
func (l *turnLine) next(saved int64) int64 {
	if l == nil {
		return saved
	}
	n := l.saved
	for seq, folder := range l.pending {
		if seq > n {
			n, saved = seq, folder
		}
	}
	return saved
}

// Turn is the round robin pick an add holds until its title is made.
type Turn struct {
	key    turnKey
	seq    int64
	folder int64
	done   bool
}

// takeTurn holds a round robin pick; the caller holds placeMu.
func takeTurn(key turnKey, folder int64) *Turn {
	l := turns[key]
	if l == nil {
		l = &turnLine{pending: map[int64]int64{}}
		turns[key] = l
	}
	l.last++
	l.pending[l.last] = folder
	return &Turn{key: key, seq: l.last, folder: folder}
}

// KeepTurn saves the round robin pick of an add whose title was made, unless
// a newer pick was saved first; nil does nothing. A turn that cannot be saved
// only makes the next title go to the same folder again.
func KeepTurn(ctx context.Context, s *database.Store, t *Turn) {
	if t == nil {
		return
	}
	placeMu.Lock()
	defer placeMu.Unlock()
	if t.done {
		return
	}
	// Saved under the lock, so saves land in the order of the picks.
	if l := turns[t.key]; l != nil && t.seq > l.saved {
		if err := s.Write(ctx, func(tx *sql.Tx) error { return setStorageGroupPicked(ctx, tx, t.key.group, t.key.kind, t.folder) }); err != nil {
			log.Printf("storage groups: saving the round robin turn: %v", err)
		} else {
			l.saved = t.seq
		}
	}
	letGo(t)
}

// DropTurn lets go of an add's round robin pick; nil does nothing. The picks
// of other adds stay.
func DropTurn(t *Turn) {
	if t == nil {
		return
	}
	placeMu.Lock()
	defer placeMu.Unlock()
	letGo(t)
}

// letGo ends a pick; the caller holds placeMu. A line with no pick left is
// forgotten: the saved turn is in the database.
func letGo(t *Turn) {
	if t.done {
		return
	}
	t.done = true
	l := turns[t.key]
	if l == nil {
		return
	}
	delete(l.pending, t.seq)
	if len(l.pending) == 0 {
		delete(turns, t.key)
	}
}

// FolderChoice is a folder a person can pick when a storage group leaves the
// pick to them.
type FolderChoice struct {
	ID        int64  `json:"id"`
	Path      string `json:"path"`
	Label     string `json:"label"`
	FreeSpace int64  `json:"free_space"`
}

// ChooseFolderError says the storage group a new title falls to leaves the
// pick of its folder to the person adding it.
type ChooseFolderError struct {
	Group   string
	Choices []FolderChoice
}

func (e *ChooseFolderError) Error() string {
	paths := make([]string, len(e.Choices))
	for i, c := range e.Choices {
		paths[i] = c.Path
	}
	return fmt.Sprintf("the storage group %s leaves the pick to you: choose one of its Library folders (%s)", e.Group, strings.Join(paths, ", "))
}

// NoStorageError says no storage group has a Library folder a new title of
// Kind can go into, with why each folder was passed over.
type NoStorageError struct {
	Kind    string
	Reasons []string
}

func (e *NoStorageError) Error() string {
	what := map[string]string{"movie": "movie", "show": "show", "music": "artist"}[e.Kind]
	if len(e.Reasons) == 0 {
		return fmt.Sprintf("no storage group has a Library folder with room for a new %s", what)
	}
	return fmt.Sprintf("no storage group has a Library folder with room for a new %s: %s", what, strings.Join(e.Reasons, "; "))
}

// PlaceRequest is what a new title's folder is picked for.
type PlaceRequest struct {
	Kind string // movie, show or music
	// PickRulesID is the Pick rules the add asked for; 0 takes any folder.
	// A folder with Pick rules of its own takes only titles on those.
	PickRulesID int64
	// DownloadPaths are the Downloader folders, for the folder checks.
	DownloadPaths []string
	// Unattended is an add nobody can be asked about (an approved request,
	// an outside list, an import): a manual group then takes its folder with
	// the most free space instead of stopping the add.
	Unattended bool
}

// Placement is where the storage groups put a new title.
type Placement struct {
	// Used is false when no turned-on storage group holds a folder of the
	// kind: the title then goes where it went before there were groups.
	Used   bool
	Folder mediafiles.LibraryFolder
	Group  string
	// Passed are the folders passed over on the way, with why.
	Passed []string
	// Turn is the round robin pick to keep once the title is made.
	Turn *Turn
}

type placeCandidate struct {
	lf   mediafiles.LibraryFolder
	free int64 // bytes free less what downloads still to import will take; -1 unknown
	size int64 // the disk's size; -1 unknown
}

// PlaceNewTitle picks the Library folder for a new title with no folder of
// its own from the storage groups. Groups are tried by priority and the first
// with a folder that can take the title wins, by its strategy. A folder can
// take it when it holds the kind, HolyArrs can write to it, its Pick rules
// (if it has its own) fit, and its disk keeps the group's free space (and
// never less than what an import keeps) after what running downloads into
// that disk will take. A group that leaves the pick to the person is a
// ChooseFolderError; no folder anywhere is a NoStorageError.
//
// dry looks without moving the round robin on.
func PlaceNewTitle(ctx context.Context, s *database.Store, req PlaceRequest, dry bool) (Placement, error) {
	// The lock is taken before the groups are read, so two adds never see
	// the same round robin turn.
	placeMu.Lock()
	defer placeMu.Unlock()
	db := s.Read()
	if !storageGroupsOn(ctx, db) {
		return Placement{}, nil
	}
	gs, err := ListStorageGroups(ctx, db)
	if err != nil {
		return Placement{}, err
	}
	folders, err := realFolders(ctx, db)
	if err != nil {
		return Placement{}, err
	}
	gs = slices.DeleteFunc(gs, func(g StorageGroup) bool {
		return !g.Enabled || !slices.ContainsFunc(g.FolderIDs, func(id int64) bool { return folders[id].Kind == req.Kind })
	})
	if len(gs) == 0 {
		return Placement{}, nil
	}
	pending := pendingByDisk(ctx, db, folders)
	p := Placement{Used: true}
	for _, g := range gs {
		var ok []placeCandidate
		for _, id := range g.FolderIDs {
			lf := folders[id]
			if lf.Kind != req.Kind {
				continue
			}
			c, why := judgeFolder(lf, g, req, pending)
			if why != "" {
				p.Passed = append(p.Passed, fmt.Sprintf("%s in %s: %s", lf.Path, g.Name, why))
				continue
			}
			ok = append(ok, c)
		}
		if len(ok) == 0 {
			continue
		}
		p.Group = g.Name
		switch g.Strategy {
		case StrategyManual:
			if req.Unattended {
				p.Folder = best(ok, func(c placeCandidate) float64 { return float64(c.free) })
				return p, nil
			}
			e := &ChooseFolderError{Group: g.Name}
			for _, c := range ok {
				e.Choices = append(e.Choices, FolderChoice{ID: c.lf.ID, Path: c.lf.Path, Label: c.lf.Label, FreeSpace: c.free})
			}
			return p, e
		case StrategyRoundRobin:
			key := turnKey{g.ID, req.Kind}
			p.Folder = roundRobin(ok, g.FolderIDs, turns[key].next(g.LastPicked[req.Kind]))
			if !dry {
				p.Turn = takeTurn(key, p.Folder.ID)
			}
		case StrategyMostFreePercent:
			p.Folder = best(ok, func(c placeCandidate) float64 {
				if c.free < 0 || c.size <= 0 {
					return -1
				}
				return float64(c.free) / float64(c.size)
			})
		default:
			p.Folder = best(ok, func(c placeCandidate) float64 { return float64(c.free) })
		}
		return p, nil
	}
	return p, &NoStorageError{Kind: req.Kind, Reasons: p.Passed}
}

// judgeFolder checks one folder of group g for a new title, rechecking it on
// disk now. It returns why the folder cannot take the title, or "".
func judgeFolder(lf mediafiles.LibraryFolder, g StorageGroup, req PlaceRequest, pending map[string]int64) (placeCandidate, string) {
	c := placeCandidate{lf: lf, free: -1, size: -1}
	if lf.LookOnly {
		return c, "HolyArrs only reads this folder"
	}
	if req.PickRulesID != 0 && lf.DefaultPickRules != nil && *lf.DefaultPickRules != req.PickRulesID {
		return c, "it keeps other Pick rules"
	}
	h := placeCheck(lf, req.DownloadPaths)
	if !h.Usable() {
		return c, strings.TrimSpace(fmt.Sprintf("the folder is not usable (%s) %s", h.State, h.Reason))
	}
	c.size = placeDiskSize(lf.Path)
	keep := max(g.MinFreeSpace, MinFreeSpace)
	if h.FreeSpace < 0 {
		if g.MinFreeSpace > 0 {
			return c, "its free space cannot be read, so the space to keep cannot be checked"
		}
		return c, ""
	}
	c.free = h.FreeSpace - pending[diskKey(lf.Path)]
	if c.free < keep {
		return c, fmt.Sprintf("%s free after downloads still to import, %s must stay free", sizeText(max(c.free, 0)), sizeText(keep))
	}
	return c, ""
}

// best is the candidate with the highest score; ties go to the first, so the
// order of the group's folders breaks them.
func best(cs []placeCandidate, score func(placeCandidate) float64) mediafiles.LibraryFolder {
	top := cs[0]
	for _, c := range cs[1:] {
		if score(c) > score(top) {
			top = c
		}
	}
	return top.lf
}

// roundRobin takes the folder after last in the group's order (order),
// wrapping around. Folders that cannot take the title now are skipped, last
// among them: the turn goes on from where last sits in the order.
func roundRobin(cs []placeCandidate, order []int64, last int64) mediafiles.LibraryFolder {
	at := slices.Index(order, last)
	if at < 0 {
		return cs[0].lf
	}
	for step := 1; step <= len(order); step++ {
		id := order[(at+step)%len(order)]
		for _, c := range cs {
			if c.lf.ID == id {
				return c.lf
			}
		}
	}
	return cs[0].lf
}

// diskKey names the disk a folder is on, or the folder itself when the disk
// cannot be told.
func diskKey(path string) string {
	if id := placeDiskID(path); id != "" {
		return "disk:" + id
	}
	return "path:" + path
}

// pendingByDisk adds up, by disk, the bytes downloads not imported yet will still
// take there once imported. A download headed for several folders on one
// disk is counted once there. A download saved on the same disk as its
// folder is hardlinked, so only what it still has to fetch counts: the rest
// already shows in the free space.
func pendingByDisk(ctx context.Context, db database.Lister, folders map[int64]mediafiles.LibraryFolder) map[string]int64 {
	out := map[string]int64{}
	f := pendingDownloads.Load()
	if f == nil {
		return out
	}
	byDL, err := activeDownloadFolders(ctx, db)
	if err != nil {
		log.Printf("storage groups: reading running downloads: %v", err)
		return out
	}
	if len(byDL) == 0 {
		return out
	}
	ids := make([]int64, 0, len(byDL))
	for id := range byDL {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	running := (*f)(ctx, ids)
	for _, dl := range ids {
		p, ok := running[dl]
		if !ok {
			continue
		}
		seen := map[string]bool{}
		for _, fid := range byDL[dl] {
			lf, ok := folders[fid]
			if !ok {
				continue
			}
			key := diskKey(lf.Path)
			if seen[key] {
				continue
			}
			seen[key] = true
			n := p.Size
			if p.SavePath != "" && diskKey(p.SavePath) == key {
				n = p.Left
			}
			out[key] += max(n, 0)
		}
	}
	return out
}

// sizeText writes bytes as GB with one decimal, or MB below 1 GB.
func sizeText(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", n>>20)
}
