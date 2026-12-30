package backups

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/files"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// migrationCopyRx matches the store's pinned pre-update copies
// (main-pre-update-0039-to-0040-<time>.db) and older builds' copies made
// before each migration (main-before-0039-<time>.db).
var migrationCopyRx = regexp.MustCompile(`^(main|events)-(?:before-(\d{4})|pre-update-(\d{4})-to-(\d{4}))-(.*)\.db$`)

type rawCopy struct {
	label       string
	path        string
	from, to    int
	at          string // the time in its name
	was, became string // the versions before and after its update, when noted
}

// AdoptMigrationCopies turns the raw database copies the store makes before
// an update into pre-update backups with a version file. The main and events
// copies of one update go into one backup, so restoring it takes both back.
// A copy that does not match its sha256 file is left where it is and
// logged. It needs no open store (the restore command uses it too).
func (m *Manager) AdoptMigrationCopies() (int, error) {
	return m.adopt(context.Background())
}

func (m *Manager) adopt(ctx context.Context) (int, error) {
	checked := map[string]bool{}
	if m.Store != nil {
		if err := m.Began(ctx); err != nil {
			return 0, err
		}
		for _, p := range m.Store.CheckedUpdateCopies() {
			checked[filepath.Clean(p)] = true
		}
	}
	es, err := os.ReadDir(m.backupDir())
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var raws []rawCopy
	for _, e := range es {
		mm := migrationCopyRx.FindStringSubmatch(e.Name())
		if mm == nil || e.IsDir() {
			continue
		}
		p := filepath.Join(m.backupDir(), e.Name())
		if !checked[filepath.Clean(p)] { // read in full for it a moment ago
			if err := database.CheckBackupSum(p); err != nil {
				log.Printf("backup: not adopting %s: %v", e.Name(), err)
				continue
			}
		}
		c := rawCopy{label: mm[1], path: p, at: mm[5]}
		c.was, c.became = database.UsedBy(p)
		if mm[2] != "" {
			c.to, _ = strconv.Atoi(mm[2])
			c.from = c.to - 1
		} else {
			c.from, _ = strconv.Atoi(mm[3])
			c.to, _ = strconv.Atoi(mm[4])
		}
		raws = append(raws, c)
	}
	if m.Store != nil && m.Off(context.Background()) {
		// Backups are off: a copy that only guarded an update this start
		// finished and checked goes; any other is still the way back.
		keep := raws[:0]
		for _, c := range raws {
			if !checked[filepath.Clean(c.path)] {
				keep = append(keep, c)
				continue
			}
			if err := os.Remove(c.path); err != nil {
				return 0, err
			}
			_ = os.Remove(c.path + ".sha256")
			log.Printf("backup: backups are off, so the checked copy from before the update was removed")
		}
		raws = keep
	}
	// Copies of more than one update are there when HolyArrs stopped before
	// it had made the earlier ones into a backup. Those of one update came
	// from the same version, and there is one of each database at most.
	sort.SliceStable(raws, func(i, j int) bool { return raws[i].at < raws[j].at })
	var groups [][]rawCopy
	for i, c := range raws {
		if i == 0 || c.was != raws[i-1].was || slices.ContainsFunc(groups[len(groups)-1], func(d rawCopy) bool { return d.label == c.label }) {
			groups = append(groups, nil)
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], c)
	}
	n := 0
	for _, g := range groups {
		from, to := g[0].was, g[0].became
		files := map[string]string{}
		var parts []string
		for _, c := range g {
			inner := database.MainFile
			if c.label == "events" {
				inner = database.EventsFile
			}
			files[inner] = c.path
			parts = append(parts, fmt.Sprintf("%s %d to %d", c.label, c.from, c.to))
		}
		sort.Strings(parts)
		edit := func(meta *Meta) {
			meta.SchemaMain, meta.SchemaEvents = 0, 0
			for _, c := range g {
				if c.label == "main" {
					meta.SchemaMain = c.from
				} else {
					meta.SchemaEvents = c.from
				}
			}
			if from != "" && from != to {
				meta.Version, meta.FromVersion, meta.ToVersion = from, from, to
				meta.Detail = fmt.Sprintf("before updating from %s to %s", from, to)
			} else {
				meta.Detail = "before updating the data (" + strings.Join(parts, ", ") + ")"
			}
		}
		at, err := time.Parse(stampLayout, g[0].at)
		if err != nil {
			at = m.now()
		}
		// The backup carries the time of the copy, so one that is there
		// already was made from it, and only removing the copy was left.
		if made := filepath.Join(m.backupDir(), fileName(KindPreUpdate, at)); !fileExists(made) {
			// A try that was cut off left this one, under the same name.
			_ = os.Remove(made + ".part")
			if m.Store != nil { // the app writes to the same disk meanwhile
				if err := m.room(m.backupDir(), "backups", sizeOfAll(g)); err != nil {
					return n, err
				}
			}
			log.Printf("backup: making the copy from before the update (%s) into a backup", strings.Join(parts, ", "))
			done := m.withoutAnswers(ctx, files)
			_, err := m.write(ctx, KindPreUpdate, at, files, edit)
			done()
			if err != nil {
				return n, err
			}
		}
		// The first one, which names the backup, goes last.
		for i := len(g) - 1; i >= 0; i-- {
			if err := os.Remove(g[i].path); err != nil {
				return n, err
			}
			_ = os.Remove(g[i].path + ".sha256")
			n++
		}
	}
	return n, nil
}

// AfterStart runs once the app started fine. It keeps the newest
// KeepPreUpdate pre-update backups (older ones go only now, after a good
// start). When this build's version differs from the last one that ran it
// makes an update backup and drops older update backups; pre-update
// backups are never dropped by that.
func (m *Manager) AfterStart(ctx context.Context) error {
	if err := m.Began(ctx); err != nil {
		return err
	}
	all, err := m.List()
	if err != nil {
		return err
	}
	kept, update := 0, false
	for _, x := range all {
		switch x.Kind {
		case KindPreUpdate:
			if kept++; kept > KeepPreUpdate {
				if err := os.Remove(x.Path); err != nil {
					log.Printf("backup: dropping old pre-update backup %s: %v", x.Name, err)
				}
			}
		case KindUpdate:
			// Only the newest update backup is kept, also when no update ran
			// since (older ones were otherwise only dropped by the next one).
			if update {
				if err := os.Remove(x.Path); err != nil {
					log.Printf("backup: dropping old update backup %s: %v", x.Name, err)
				}
			}
			update = true
		}
	}
	last, err := m.setting(ctx, settingUpdateDue)
	if err != nil || last == "" {
		return err
	}
	if !m.Off(ctx) {
		if err := m.roomFor(); err != nil {
			return err
		}
		log.Printf("backup: version %s -> %s, making a backup", last, m.Version)
		b, err := m.Create(ctx, KindUpdate)
		if err != nil {
			return fmt.Errorf("backup after the update: %w", err)
		}
		log.Printf("backup: version %s -> %s, made %s", last, m.Version, b.Name)
		all, err := m.List()
		if err != nil {
			return err
		}
		for _, x := range all {
			if x.Kind == KindUpdate && x.CreatedAt.Before(b.CreatedAt) {
				_ = os.Remove(x.Path)
			}
		}
	}
	// Nothing is left to do, so a busy database here is no failed backup: at
	// worst the next start makes it again.
	if err := m.setSetting(ctx, settingUpdateDue, "", domain.System); err != nil {
		log.Printf("backup: could not note that the backup for %s is done: %v", m.Version, err)
	}
	return nil
}

// NewestPreUpdate returns the newest pre-update backup this build can
// restore. After going back more than one update (1.2 to 1.0) the newest
// one holds data from 1.1, which this build cannot read, so it is passed
// over for the one taken before the update from this build. When none
// fits, the newest is returned (and Stage says why it cannot be used).
func (m *Manager) NewestPreUpdate() (Info, error) {
	all, err := m.List()
	if err != nil {
		return Info{}, err
	}
	sm, se := database.SchemaVersions()
	var newest *Info
	for i, x := range all {
		if x.Kind != KindPreUpdate {
			continue
		}
		if newest == nil {
			newest = &all[i]
		}
		if meta, ok := readMeta(x.Path); ok && meta.SchemaMain <= sm && meta.SchemaEvents <= se {
			return x, nil
		}
	}
	if newest != nil {
		return *newest, nil
	}
	return Info{}, errors.New("there is no pre-update backup")
}

// StageNamed checks a backup from the backups folder and stages it, like an
// upload.
func (m *Manager) StageNamed(_ context.Context, name string) error {
	return m.StageFor(name, nil)
}

func (m *Manager) path(name string) (string, error) {
	if _, _, ok := parseName(name); !ok || filepath.Base(name) != name {
		return "", errors.New("no such backup")
	}
	return filepath.Join(m.backupDir(), name), nil
}

// Delete removes one backup.
func (m *Manager) Delete(name string) error {
	p, err := m.path(name)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

// Open opens one backup for download.
func (m *Manager) Open(name string) (*os.File, error) {
	p, err := m.path(name)
	if err != nil {
		return nil, err
	}
	return os.Open(p)
}

// MaxUpload is the largest restore zip accepted. Backups are made with no
// size cap, so a restore must take what a big Library's backup reaches;
// the limit that matters is the free space checked while unpacking.
const MaxUpload = 256 << 30

// maxUnpacked caps all entries of a restore zip together, so a zip that
// unpacks far beyond its size is refused.
var maxUnpacked int64 = MaxUpload

// unpackHeadroom stays free on the config disk while a restore uploads
// and unpacks, so the running HolyArrs can still write its databases.
const unpackHeadroom = 512 << 20

// stageMu lets one restore stage at a time.
var stageMu sync.Mutex

// maxMeta caps backup.json, which is read whole into memory.
const maxMeta = 1 << 20

// noRoomForBackup is said when the config disk cannot hold a restore.
const noRoomForBackup = "Not enough free space for the backup on the disk that holds the config folder. Free some space there"

var allowed = map[string]bool{MetaFile: true, database.MainFile: true, database.EventsFile: true}

// Stage checks an uploaded backup and puts it in place for the next start.
// Nothing is staged unless every check passes.
func (m *Manager) Stage(_ context.Context, r io.Reader) error { return m.stage(r, nil) }

func (m *Manager) stage(r io.Reader, reads func(dir string) error) (err error) {
	tmp, err := os.MkdirTemp(m.Dir, ".restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	// The zip and then its unpacked databases go on the config disk, so
	// both stay within its free space, less the headroom. Unknown free
	// space leaves only the ceilings.
	free := m.FreeSpace
	if free == nil {
		free = importer.FreeSpace
	}
	room := func() (int64, bool) {
		if n := free(m.Dir); n >= 0 {
			return max(n-unpackHeadroom, 0), true
		}
		return 0, false
	}
	zipLimit, zipSpace := int64(MaxUpload), false
	if n, ok := room(); ok && n < zipLimit {
		zipLimit, zipSpace = n, true
	}
	zp := filepath.Join(tmp, "upload.zip")
	f, err := os.OpenFile(zp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	n, err := files.CopyData(f, io.LimitReader(r, zipLimit+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > zipLimit && zipSpace {
		return errors.New(noRoomForBackup)
	}
	if n > zipLimit {
		return errors.New("the backup is too large")
	}
	// One restore unpacks and stages at a time: two would count the same
	// free space and replace each other's staged backup. The lock is taken
	// only now the upload has arrived, so a slow upload holds no one up;
	// the free space is measured again below.
	stageMu.Lock()
	defer stageMu.Unlock()
	zr, err := zip.OpenReader(zp)
	if err != nil {
		return errors.New("this is not a zip file")
	}
	defer zr.Close()
	out := filepath.Join(tmp, "files")
	if err := os.Mkdir(out, 0o750); err != nil {
		return err
	}
	// Measured again now the zip is on the disk.
	limit, spaceBound := maxUnpacked, false
	if n, ok := room(); ok && n < limit {
		limit, spaceBound = n, true
	}
	// The sizes the zip declares are refused up front when they cannot
	// fit; the bytes really read are capped below, as a zip can lie.
	var declared uint64
	for _, zf := range zr.File {
		// Capped as it adds up, so huge declared sizes cannot wrap around.
		declared = min(declared+min(zf.UncompressedSize64, uint64(limit)+1), uint64(limit)+1)
	}
	if declared > uint64(limit) && spaceBound {
		return errors.New(noRoomForBackup)
	}
	if declared > uint64(limit) {
		return errors.New("the backup unpacks too large")
	}
	var meta *Meta
	got := map[string]bool{}
	var total int64
	for _, zf := range zr.File {
		if !allowed[zf.Name] || got[zf.Name] {
			return fmt.Errorf("the backup holds an unexpected entry %q", zf.Name)
		}
		got[zf.Name] = true
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		dst := filepath.Join(out, zf.Name)
		w, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			rc.Close()
			return err
		}
		allow := limit - total
		if zf.Name == MetaFile {
			allow = min(allow, maxMeta)
		}
		n, err := io.Copy(w, io.LimitReader(rc, allow+1))
		total += n
		rc.Close()
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return fmt.Errorf("reading %s from the backup: %w", zf.Name, err)
		}
		if zf.Name == MetaFile && n > maxMeta {
			return errors.New("backup.json is damaged")
		}
		if total > limit && spaceBound {
			return errors.New(noRoomForBackup)
		}
		if total > limit {
			return errors.New("the backup unpacks too large")
		}
		if zf.Name == MetaFile {
			b, _ := os.ReadFile(dst)
			meta = &Meta{}
			if err := json.Unmarshal(b, meta); err != nil {
				return errors.New("backup.json is damaged")
			}
		}
	}
	if meta == nil || meta.App != "holyarrs" {
		return errors.New("this is not a HolyArrs backup")
	}
	if !got[database.MainFile] && (reads == nil || !got[database.EventsFile]) {
		return errors.New("the backup holds no database")
	}
	sm, se := database.SchemaVersions()
	if meta.SchemaMain > sm || meta.SchemaEvents > se {
		return fmt.Errorf("the backup comes from a newer HolyArrs (%s); update first", meta.Version)
	}
	for name := range got {
		if name == MetaFile {
			continue
		}
		if err := integrity(filepath.Join(out, name)); err != nil {
			return fmt.Errorf("%s in the backup is damaged: %w", name, err)
		}
	}
	if m.CheckKey != nil && got[database.MainFile] {
		if err := m.CheckKey(filepath.Join(out, database.MainFile)); err != nil {
			return fmt.Errorf("the backup's secrets cannot be read with this master key (moving to a new machine? see \"Move to a new machine\" in the HolyArrs docs, in docs/run/backups.md): %w", err)
		}
	}
	// The new restore is marked ready before it takes the staged place, and
	// a restore staged before stays until the new one is in place, so a
	// failure here never leaves neither.
	if err := os.WriteFile(filepath.Join(out, readyFile), []byte(meta.CreatedAt.Format(time.RFC3339)+"\n"), 0o600); err != nil {
		return err
	}
	if reads != nil {
		if err := reads(out); err != nil {
			return err
		}
	}
	staged := filepath.Join(m.Dir, StagedDir)
	prev := filepath.Join(tmp, "previous")
	hadPrev := os.Rename(staged, prev) == nil
	if err := os.Rename(out, staged); err != nil {
		if hadPrev {
			_ = os.Rename(prev, staged)
		}
		return err
	}
	return nil
}

func integrity(path string) error {
	db, err := sql.Open("sqlite", database.FileURI(path)+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var res string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&res); err != nil {
		return err
	}
	if res != "ok" {
		return errors.New(res)
	}
	return nil
}

// Staged reports whether a restore waits for the next start.
func Staged(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, StagedDir, readyFile))
	return err == nil
}

// applyRename is os.Rename; tests replace it to exercise interrupted restore
// swaps without depending on platform-specific file locking.
var applyRename = os.Rename

// JournalFile, in the config folder, lists the moves of a restore in
// progress. If it is still there at the next start, the restore was cut
// off: it is finished, or undone, before the store opens.
const JournalFile = "restore.journal"

type journalMove struct {
	From string `json:"from"` // relative to the config folder
	To   string `json:"to"`
}

type journal struct {
	Keep  string        `json:"keep"`
	Moves []journalMove `json:"moves"`
}

func writeJournal(dir string, j journal) error {
	b, err := json.Marshal(j)
	if err != nil {
		return err
	}
	p := filepath.Join(dir, JournalFile)
	// A killed restore can leave the .tmp behind, and on Windows a file
	// another process just let go of can still refuse to open or rename for
	// a moment, so a stale one is removed and sharing errors are retried.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if err := os.Remove(p + ".tmp"); err != nil && !errors.Is(err, os.ErrNotExist) && !sharingErr(err) {
			return err
		}
		err := files.WriteFileSynced(p, b, 0o600)
		if err == nil || !sharingErr(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// sharingErr reports errors Windows gives while another handle or mapping
// still holds a file (sharing violation, lock violation, access denied,
// user-mapped section).
func sharingErr(err error) bool {
	if err == nil || runtime.GOOS != "windows" {
		return false
	}
	var en syscall.Errno
	if errors.As(err, &en) {
		switch en {
		case 5, 32, 33, 1224: // access denied, sharing, lock, user-mapped section
			return true
		}
	}
	return errors.Is(err, os.ErrPermission)
}

func removeJournal(dir string) error {
	if err := os.Remove(filepath.Join(dir, JournalFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return files.SyncDir(dir)
}

func syncMoveDirs(dir string, j journal) error {
	seen := map[string]bool{}
	for _, m := range j.Moves {
		for _, p := range []string{m.From, m.To} {
			d := filepath.Dir(filepath.Join(dir, p))
			if seen[d] {
				continue
			}
			seen[d] = true
			// A folder already gone (restore-staged removed just before a
			// cut-off) has nothing left to sync.
			if err := files.SyncDir(d); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

func present(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// undoMoves puts back moves that were done, newest first.
func undoMoves(dir string, done []journalMove) error {
	var errs []error
	for i := len(done) - 1; i >= 0; i-- {
		if err := applyRename(filepath.Join(dir, done[i].To), filepath.Join(dir, done[i].From)); err != nil {
			errs = append(errs, fmt.Errorf("putting %s back: %w", done[i].From, err))
		}
	}
	return errors.Join(errs...)
}

// donePrefix counts the moves done before a stop. Moves run in order, and a
// later move can fill a name an earlier one emptied (the restored database
// takes the old one's name), so each count is played through from the start
// and the one that best fits the files on disk wins (the first on a tie).
func donePrefix(dir string, j journal) int {
	// A name is there at the start when its first use is as a move's source.
	start := map[string]bool{}
	for _, m := range j.Moves {
		if _, seen := start[m.From]; !seen {
			start[m.From] = true
		}
		if _, seen := start[m.To]; !seen {
			start[m.To] = false
		}
	}
	real := map[string]bool{}
	state := map[string]bool{}
	for name, v := range start {
		real[name] = present(filepath.Join(dir, name))
		state[name] = v
	}
	best, bestOff := 0, -1
	for k := 0; k <= len(j.Moves); k++ {
		if k > 0 {
			state[j.Moves[k-1].From], state[j.Moves[k-1].To] = false, true
		}
		off := 0
		for name, want := range state {
			if real[name] != want {
				off++
			}
		}
		if bestOff < 0 || off < bestOff {
			best, bestOff = k, off
		}
	}
	return best
}

// allMoved reports whether every move's new name is there.
func allMoved(dir string, j journal) bool {
	for _, m := range j.Moves {
		if !present(filepath.Join(dir, m.To)) {
			return false
		}
	}
	return true
}

// recoverJournal finishes a restore that was cut off, or undoes it when it
// cannot be finished, so the live files are never a mix of old and new.
func recoverJournal(dir string) error {
	b, err := os.ReadFile(filepath.Join(dir, JournalFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var j journal
	if err := json.Unmarshal(b, &j); err != nil || len(j.Moves) == 0 {
		// Written through a synced rename, so a bad journal was never used.
		log.Printf("backup: ignoring an unreadable %s", JournalFile)
		return removeJournal(dir)
	}
	// Cut off after restore-staged was removed: every move was done and
	// synced, so only the journal is left to clear.
	if !present(filepath.Join(dir, StagedDir)) && allMoved(dir, j) {
		log.Printf("backup: a restore was cut off after it had finished; the replaced databases are in %s", filepath.Join(dir, j.Keep))
		return removeJournal(dir)
	}
	done := donePrefix(dir, j)
	forward := func() error {
		for _, m := range j.Moves[done:] {
			from, to := filepath.Join(dir, m.From), filepath.Join(dir, m.To)
			if !present(from) || present(to) {
				return fmt.Errorf("%s -> %s: the files are not where the journal expects", m.From, m.To)
			}
			if err := applyRename(from, to); err != nil {
				return err
			}
			done++
		}
		return nil
	}
	if err := forward(); err != nil {
		log.Printf("backup: a restore was cut off and cannot be finished (%v); undoing it", err)
		if uerr := undoMoves(dir, j.Moves[:done]); uerr != nil {
			return fmt.Errorf("a restore was cut off and could not be undone: %w", errors.Join(err, uerr))
		}
		if err := syncMoveDirs(dir, j); err != nil {
			return err
		}
		log.Printf("backup: the cut-off restore was undone; the data from before it is back in place")
		if j.Keep != "" {
			_ = os.Remove(filepath.Join(dir, j.Keep)) // only when empty
		}
		return removeJournal(dir)
	}
	if err := syncMoveDirs(dir, j); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(dir, StagedDir)); err != nil {
		return err
	}
	log.Printf("backup: a restore was cut off and has been finished; the replaced databases are in %s", filepath.Join(dir, j.Keep))
	return removeJournal(dir)
}

// ApplyStaged swaps a staged restore in. Call it before the store opens.
// The databases it replaces are kept in backups/before-restore-<time>. The
// moves are written to a journal first, so a restore cut off part way is
// finished (or undone) on the next call.
func ApplyStaged(dir string) (bool, error) {
	if err := recoverJournal(dir); err != nil {
		return false, err
	}
	staged := filepath.Join(dir, StagedDir)
	if !Staged(dir) {
		if _, err := os.Stat(staged); err == nil {
			_ = os.RemoveAll(staged) // half-written: never use it
		}
		return false, nil
	}
	keepRel := filepath.Join("backups", "before-restore-"+time.Now().UTC().Format(stampLayout))
	keep := filepath.Join(dir, keepRel)
	if err := os.MkdirAll(keep, 0o750); err != nil {
		return false, err
	}
	j := journal{Keep: keepRel}
	for _, db := range []string{database.MainFile, database.EventsFile} {
		if _, err := os.Stat(filepath.Join(staged, db)); err != nil {
			continue // not in the backup: keep the current one
		}
		// -journal too: a rollback journal left beside a restored file would be
		// played back into it.
		for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
			if present(filepath.Join(dir, db+suffix)) {
				j.Moves = append(j.Moves, journalMove{From: db + suffix, To: filepath.Join(keepRel, db+suffix)})
			}
		}
		j.Moves = append(j.Moves, journalMove{From: filepath.Join(StagedDir, db), To: db})
	}
	if err := writeJournal(dir, j); err != nil {
		return false, err
	}
	for i, m := range j.Moves {
		if err := applyRename(filepath.Join(dir, m.From), filepath.Join(dir, m.To)); err != nil {
			// Put staged databases back too, so the restore stays retryable.
			if uerr := undoMoves(dir, j.Moves[:i]); uerr != nil {
				return false, errors.Join(err, uerr)
			}
			_ = os.Remove(keep)
			if rerr := removeJournal(dir); rerr != nil {
				return false, errors.Join(err, rerr)
			}
			return false, err
		}
	}
	if err := syncMoveDirs(dir, j); err != nil {
		return true, err
	}
	if err := os.RemoveAll(staged); err != nil {
		return true, err
	}
	if err := removeJournal(dir); err != nil {
		return true, err
	}
	log.Printf("backup: restored the staged backup; the replaced databases are in %s", keep)
	return true, nil
}
