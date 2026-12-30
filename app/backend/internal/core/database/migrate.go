package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/files"
)

// backupTries is how many times the pre-update backup is tried.
const backupTries = 3

// SkipSpaceCheckEnv set to yes skips the free space check before an update.
const SkipSpaceCheckEnv = "HOLYARRS_SKIP_SPACE_CHECK"

// forbiddenStmt matches statements a migration must not run. BEGIN inside a
// trigger (BEGIN ... END) is allowed; a transaction BEGIN is not.
var forbiddenStmt = regexp.MustCompile(`(?im)(^|;)\s*(PRAGMA\b|VACUUM\b|COMMIT\b|END\s+TRANSACTION\b|ROLLBACK\b|BEGIN\s*(;|\z|TRANSACTION\b|DEFERRED\b|IMMEDIATE\b|EXCLUSIVE\b))`)

// Errors that stop an update of the data before (or right after) it runs.
// The data is left as it was, or the pinned backup is named.
var (
	ErrNoSpace     = errors.New("not enough free space")
	ErrBackup      = errors.New("the backup before the update failed")
	ErrCheckFailed = errors.New("the data check after the update failed")
	ErrMigration   = errors.New("the update of the data failed")
)

// Test hooks: free space on a folder's disk, whether two folders share a
// disk, and the pre-update backup.
var (
	freeSpace  = files.DiskFree
	sameVolume = files.OnSameVolume
	takeBackup = pinnedBackup
)

type migration struct {
	version int
	name    string
	sql     string
}

// NewerDataError means a database holds migrations this build does not know:
// a newer HolyArrs ran on this config folder. Nothing is changed.
type NewerDataError struct {
	Label      string
	Have, Know int
}

type querier interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

// Migration is one numbered SQL step of the built-in schema.
type Migration struct {
	Version int
	Name    string
	SQL     string
}

// SchemaVersion is the newest migration applied to db, read the way the
// migrator reads it (doctor uses it to tell a database still being set up).
func SchemaVersion(db *sql.DB) (int, error) { return version(db) }

func (e *NewerDataError) Error() string {
	return fmt.Sprintf("this data is from a newer HolyArrs (schema %d, this build knows %d). Run that version again, or restore a backup.", e.Have, e.Know)
}

// CheckBackupSum compares a pre-update backup with the sha256 file written
// next to it. A backup without that file (an older build's) passes.
func CheckBackupSum(p string) error {
	b, err := os.ReadFile(p + ".sha256")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	want, _, _ := strings.Cut(string(b), " ")
	got, err := fileSHA256(p)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%s does not match its sha256 file", filepath.Base(p))
	}
	return nil
}

// usedMark begins the line MarkUsed adds to a copy's sha256 file.
const usedMark = "\n# used: "

// MarkUsed notes, in the sha256 file of a pre-update backup, that HolyArrs now
// runs on this data and which versions ran before and after the backup. The
// first note stays. The backup lacks what is written from here on, so a later
// update never resumes with it.
func MarkUsed(p, from, to string) error {
	b, err := os.ReadFile(p + ".sha256")
	if errors.Is(err, os.ErrNotExist) || strings.Contains(string(b), usedMark) {
		return nil
	}
	if err != nil {
		return err
	}
	return files.WriteFileSynced(p+".sha256", []byte(strings.TrimRight(string(b), "\n")+usedMark+from+" > "+to+"\n"), 0o600)
}

// UsedBy returns the versions MarkUsed noted ("" when it did not, or when the
// version is not known).
func UsedBy(p string) (from, to string) {
	b, _ := os.ReadFile(p + ".sha256")
	_, note, _ := strings.Cut(string(b), usedMark)
	from, to, _ = strings.Cut(strings.TrimSuffix(note, "\n"), " > ")
	return from, to
}

// EmbeddedMigrations lists the built-in steps of one database in order. dir
// is "migrations/main" or "migrations/events". Tests of other packages use it
// to build older schemas.
func EmbeddedMigrations(dir string) ([]Migration, error) {
	src, err := fs.Sub(embedded, dir)
	if err != nil {
		return nil, err
	}
	ms, err := loadMigrations(src)
	if err != nil {
		return nil, err
	}
	out := make([]Migration, len(ms))
	for i, m := range ms {
		out[i] = Migration{Version: m.version, Name: m.name, SQL: m.sql}
	}
	return out, nil
}

func loadMigrations(src fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(src, ".")
	if err != nil {
		return nil, err
	}
	var out []migration
	seen := map[int]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		num, _, _ := strings.Cut(e.Name(), "_")
		v, err := strconv.Atoi(num)
		if err != nil || v <= 0 {
			return nil, fmt.Errorf("migration %q must start with a positive number and an underscore", e.Name())
		}
		if prev, dup := seen[v]; dup {
			return nil, fmt.Errorf("migrations %q and %q share number %d", prev, e.Name(), v)
		}
		seen[v] = e.Name()
		b, err := fs.ReadFile(src, e.Name())
		if err != nil {
			return nil, err
		}
		sql := string(b)
		if bad := forbiddenStmt.FindString(stripComments(sql)); bad != "" {
			return nil, fmt.Errorf("migration %q has %q: migrations run in a transaction on a managed connection and must not hold PRAGMA, VACUUM, BEGIN or COMMIT", e.Name(), strings.TrimSpace(bad))
		}
		out = append(out, migration{version: v, name: e.Name(), sql: sql})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

func stripComments(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if j := strings.Index(l, "--"); j >= 0 {
			lines[i] = l[:j]
		}
	}
	return strings.Join(lines, "\n")
}

func version(db *sql.DB) (int, error) {
	var v sql.NullInt64
	if err := db.QueryRow("SELECT max(version) FROM schema_migrations").Scan(&v); err != nil {
		return 0, err
	}
	return int(v.Int64), nil
}

// headroom is the free space kept on top of what a backup or update
// needs: 10% of the database, at least 50 MB.
func headroom(size int64) uint64 {
	return max(uint64(50<<20), uint64(size)/10)
}

func skipSpaceCheck() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(SkipSpaceCheckEnv))) {
	case "yes", "1", "true", "on":
		return true
	}
	return false
}

// plan makes sure schema_migrations exists and returns the pending
// migrations and the version applied. Data newer than this build is refused.
func plan(w *writer, src fs.FS, label string) ([]migration, int, error) {
	ms, err := loadMigrations(src)
	if err != nil {
		return nil, 0, err
	}
	err = w.doUncapped(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations(
			version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL)`)
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	cur, err := version(w.db)
	if err != nil {
		return nil, 0, err
	}
	know := 0
	if len(ms) > 0 {
		know = ms[len(ms)-1].version
	}
	if cur > know {
		return nil, 0, &NewerDataError{Label: label, Have: cur, Know: know}
	}
	var out []migration
	for _, m := range ms {
		if m.version > cur {
			out = append(out, m)
		}
	}
	return out, cur, nil
}

// migrate applies pending migrations in order. When the database already
// held data it first takes one backup (pinned: the way back from this
// update), after checking there is room for it and the update.
// Migrations run with synchronous=FULL and the result is checked.
// onUpdating, when set, is called before existing data is updated.
func migrate(w *writer, path string, ms []migration, cur int, backupDir, label string, onUpdating func()) (string, error) {
	if len(ms) == 0 {
		return "", nil
	}
	pinned, resumed := "", false
	// An update of existing data says what it is doing (the saved log
	// level is not applied yet): on a big library it takes a while.
	began, to := time.Now(), ms[len(ms)-1].version
	if cur > 0 {
		log.Printf("store: updating %s data from %04d to %04d (%d steps)", label, cur, to, len(ms))
		if onUpdating != nil {
			onUpdating()
		}
		if err := os.MkdirAll(backupDir, 0o750); err != nil {
			return "", fmt.Errorf("%w (%s): the backups folder %s cannot be made: %v; the data was not changed", ErrBackup, label, backupDir, err)
		}
		stale, _ := filepath.Glob(filepath.Join(backupDir, label+"-pre-update-*.db.partial*"))
		for _, p := range stale {
			_ = os.Remove(p)
		}
		if skipSpaceCheck() {
			log.Printf("store: %s=yes, so the free space check before the %s update is skipped", SkipSpaceCheckEnv, label)
		} else if err := checkSpace(path, filepath.Dir(path), backupDir); err != nil {
			return "", err
		}
		var err error
		if kept, from := cutOffBackup(backupDir, label, w.owner.ranAt()); kept != "" {
			log.Printf("store: resuming an update that was cut off; keeping the backup from %d (%s)", from, kept)
			pinned, resumed = kept, from < cur
		}
		if pinned == "" {
			log.Printf("store: backing up %s data first", label)
		}
		for try := 1; pinned == "" && try <= backupTries; try++ {
			if pinned, err = takeBackup(w, backupDir, label, cur, to); err == nil {
				break
			}
			log.Printf("store: backup before the %s update (try %d of %d): %v", label, try, backupTries, err)
		}
		if err != nil {
			return "", fmt.Errorf("%w (%s, %d tries): %v; the data was not changed", ErrBackup, label, backupTries, err)
		}
	}
	// Every PRAGMA and migration runs on one connection, so a setting can
	// never land on a different (or recycled) one.
	ctx := context.Background()
	conn, err := w.db.Conn(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	// foreign_keys can only change outside a transaction; migrations that
	// rebuild tables need it off, and each one is checked before commit.
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
		return "", err
	}
	defer func() { _, _ = conn.ExecContext(ctx, "PRAGMA foreign_keys=ON") }()
	if _, err := conn.ExecContext(ctx, "PRAGMA synchronous=FULL"); err != nil {
		return "", err
	}
	// Back to the writer's own level: FULL stays FULL with a rollback
	// journal (Unraid share).
	after := "NORMAL"
	if w.rollback {
		after = "FULL"
	}
	defer func() { _, _ = conn.ExecContext(ctx, "PRAGMA synchronous="+after) }()
	before, err := schemaOf(conn)
	if err != nil {
		return "", err
	}
	if resumed {
		before = nil // what the steps before the cut changed was never checked
	}
	for i, m := range ms {
		// Written before the step runs, so a long one is named.
		if cur > 0 {
			log.Printf("store: %s update step %d of %d: %s", label, i+1, len(ms), m.name)
		}
		err := func() error {
			tx, err := conn.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			defer func() { _ = tx.Rollback() }()
			if _, err := tx.Exec(m.sql); err != nil {
				return err
			}
			if _, err := tx.Exec("INSERT INTO schema_migrations(version, name, applied_at) VALUES (?, ?, ?)",
				m.version, m.name, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
				return err
			}
			if bad, err := foreignKeyCheck(tx); err != nil {
				return err
			} else if bad != "" {
				return fmt.Errorf("foreign key check: %s", bad)
			}
			return tx.Commit()
		}()
		if err != nil {
			return "", fmt.Errorf("%w: migration %s (%s): %v; this step was undone", ErrMigration, m.name, label, err)
		}
	}
	if cur > 0 {
		log.Printf("store: checking %s data after the update", label)
	}
	// Only the tables and indexes these steps made or altered are checked, not
	// rows a step rewrote in place. A check of the whole file reads every page
	// in tree order, which takes most of an hour on a large library on a small
	// machine, and the copy from before the update is there. Foreign keys were
	// checked inside each step.
	res, err := checkChanged(conn, before)
	if err != nil || res != "ok" {
		if err != nil {
			res = err.Error()
		}
		where := "this was new data, so there is no backup"
		if pinned != "" {
			where = "restore the backup " + pinned
		}
		return "", fmt.Errorf("%w (%s): %s; %s", ErrCheckFailed, label, res, where)
	}
	if cur > 0 {
		log.Printf("store: %s data updated to %04d in %s", label, to, time.Since(began).Round(time.Millisecond))
	}
	return pinned, nil
}

// schemaOf describes every table and index, keyed by kind and name, with the
// table it belongs to first.
func schemaOf(q querier) (map[string][2]string, error) {
	rows, err := q.QueryContext(context.Background(),
		"SELECT type || ' ' || name, tbl_name, rootpage || ' ' || coalesce(sql, '') FROM sqlite_schema WHERE type IN ('table', 'index')")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][2]string{}
	for rows.Next() {
		var key, table, def string
		if err := rows.Scan(&key, &table, &def); err != nil {
			return nil, err
		}
		out[key] = [2]string{table, def}
	}
	return out, rows.Err()
}

// changedTables lists the tables that are new or changed since before, or
// have a new or changed index.
func changedTables(q querier, before map[string][2]string) ([]string, error) {
	now, err := schemaOf(q)
	if err != nil {
		return nil, err
	}
	var out []string
	for key, v := range now {
		if before[key] != v && !slices.Contains(out, v[0]) {
			out = append(out, v[0])
		}
	}
	sort.Strings(out)
	return out, nil
}

// checkChanged runs integrity_check on each table changed since before and its
// indexes, or on the whole file when before is nil; "ok" means sound.
func checkChanged(q querier, before map[string][2]string) (string, error) {
	if before == nil {
		return integrityCheck(q, "")
	}
	tables, err := changedTables(q, before)
	if err != nil {
		return "", err
	}
	for _, t := range tables {
		res, err := integrityCheck(q, t)
		if err != nil || res != "ok" {
			return res, err
		}
	}
	return "ok", nil
}

// integrityCheck runs PRAGMA integrity_check on one table, or on the whole
// file when table is ""; "ok" means sound.
func integrityCheck(q querier, table string) (string, error) {
	check := "PRAGMA integrity_check"
	if table != "" {
		check += `("` + strings.ReplaceAll(table, `"`, `""`) + `")`
	}
	rows, err := q.QueryContext(context.Background(), check)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return "", err
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return strings.Join(out, "; "), nil
}

// foreignKeyCheck returns "" when no row breaks a foreign key, otherwise
// the first broken row (table, rowid, parent).
func foreignKeyCheck(q querier) (string, error) {
	rows, err := q.QueryContext(context.Background(), "PRAGMA foreign_key_check")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	if !rows.Next() {
		return "", rows.Err()
	}
	var table, parent string
	var rowid sql.NullInt64
	var fkid int
	if err := rows.Scan(&table, &rowid, &parent, &fkid); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s row %d points to a missing %s", table, rowid.Int64, parent), nil
}

// checkSpace refuses when the backups disk cannot hold a copy of the
// database (plus headroom), or the data disk cannot hold one and a half
// copies (the update's own growth, plus headroom). One disk needs both.
// When free space cannot be measured (some filesystems) it warns and lets
// the update go on: only a measured shortage refuses.
func checkSpace(dbPath, dataDir, backupDir string) error {
	size := int64(0)
	for _, p := range []string{dbPath, dbPath + "-wal"} {
		if fi, err := os.Stat(p); err == nil {
			size += fi.Size()
		}
	}
	needBackup, needData := uint64(size)+headroom(size), uint64(size)*3/2+headroom(size)
	same, err := sameVolume(dataDir, backupDir)
	if err != nil {
		log.Printf("store: warning: cannot tell whether %s and %s share a disk (%v); checking each on its own", dataDir, backupDir, err)
		same = false
	}
	type need struct {
		dir string
		n   uint64
	}
	needs := []need{{backupDir, needBackup}, {dataDir, needData}}
	if same {
		needs = []need{{dataDir, needBackup + needData}}
	}
	for _, n := range needs {
		have, err := freeSpace(n.dir)
		if err != nil {
			log.Printf("store: warning: cannot measure free space on %s (%v); updating anyway (needs about %s)", n.dir, err, humanSize(n.n))
			continue
		}
		if have < n.n {
			return fmt.Errorf("%w: need %s, have %s on %s", ErrNoSpace, humanSize(n.n), humanSize(have), n.dir)
		}
	}
	return nil
}

// humanSize writes a byte count as 1.5 GB, 200.0 MB or 12 B.
func humanSize(n uint64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	f, i := float64(n)/1024, 0
	for f >= 1024 && i < 4 {
		f /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %cB", f, "KMGTP"[i])
}

// cutOffBackup returns the newest raw pre-update copy for label that matches
// its sha256 file and was left by an update that was cut off, and the schema it
// was taken at. ran is when the version that last ran on the data first did: a
// copy HolyArrs has run since is passed over, as it lacks what was written
// after it and only waits to be made into a backup.
func cutOffBackup(backupDir, label string, ran time.Time) (string, int) {
	ps, _ := filepath.Glob(filepath.Join(backupDir, label+"-pre-update-*.db"))
	sort.Sort(sort.Reverse(sort.StringSlice(ps)))
	for _, p := range ps {
		if b, err := os.ReadFile(p + ".sha256"); err != nil || strings.Contains(string(b), usedMark) {
			continue
		}
		var from, to int
		var at string
		rest := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(p), label+"-pre-update-"), ".db")
		if _, err := fmt.Sscanf(rest, "%04d-to-%04d-%s", &from, &to, &at); err != nil {
			continue
		}
		// Older builds do not mark their copies, so the time tells.
		if made, err := time.Parse(copyTime, at); err != nil || ran.After(made) {
			continue
		}
		if err := CheckBackupSum(p); err != nil {
			log.Printf("store: not resuming with %s: %v", filepath.Base(p), err)
			continue
		}
		return p, from
	}
	return "", 0
}

// VersionSetting is the this_app setting that names the version that last ran
// on the data. It is saved before that version first serves.
const VersionSetting = "app_version"

// ranAt is when the version that last ran on the data first did, zero when
// that is not known.
func (s *Store) ranAt() time.Time {
	if s == nil {
		return time.Time{}
	}
	var at string
	_ = s.main.db.QueryRow("SELECT updated_at FROM settings WHERE grp = 'this_app' AND key = ?", VersionSetting).Scan(&at)
	t, _ := time.Parse(time.RFC3339Nano, at)
	return t
}

// copyTime is how a raw copy's name holds the time it was made.
const copyTime = "20060102T150405.000Z"

// copyCheckTime is how long the check of the copy before an update may take.
var copyCheckTime = 30 * time.Second

// pinnedBackup copies the database page by page to a .partial file, checks
// the copy, writes its sha256 next to it and only then names it .db. It
// returns the backup's path. The app is down meanwhile, so the file is read
// from start to end: writing the data anew (VACUUM INTO) reads it in tree
// order, a seek for each page, which takes up to an hour on a large library.
func pinnedBackup(w *writer, backupDir, label string, from, to int) (string, error) {
	if _, err := w.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return "", fmt.Errorf("checkpoint: %w", err)
	}
	name := fmt.Sprintf("%s-pre-update-%04d-to-%04d-%s.db", label, from, to, time.Now().UTC().Format(copyTime))
	final := filepath.Join(backupDir, name)
	part := final + ".partial"
	fail := func(err error) (string, error) {
		_ = os.Remove(part)
		return "", err
	}
	if err := steppedCopy(w.db, part, -1); err != nil {
		return fail(fmt.Errorf("copy: %w", err))
	}
	ownerOnly(part)
	if err := checkCopy(part); err != nil {
		return fail(fmt.Errorf("check: %w", err))
	}
	sum, err := fileSHA256(part)
	if err != nil {
		return fail(err)
	}
	if err := files.SyncFile(part); err != nil {
		return fail(fmt.Errorf("sync: %w", err))
	}
	if err := files.WriteFileSynced(final+".sha256", []byte(sum+"  "+name+"\n"), 0o600); err != nil {
		return fail(err)
	}
	if err := os.Rename(part, final); err != nil {
		_ = os.Remove(final + ".sha256")
		return fail(err)
	}
	if err := files.SyncDir(backupDir); err != nil {
		return "", fmt.Errorf("sync %s: %w", backupDir, err)
	}
	log.Printf("store: backup before the %s update %04d -> %04d: %s (sha256 %s)", label, from, to, final, sum)
	return final, nil
}

// checkCopy makes the copy one plain file (it says WAL when the data does) and
// refuses it when it is damaged, as the data then is too. The check reads in
// tree order as well, so on a large copy it stops when its time is up: going
// back checks all of it.
func checkCopy(p string) error {
	db, err := sql.Open("sqlite", fileURI(p))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	// EXCLUSIVE: a WAL file otherwise needs shared memory, which a backups
	// folder on a network share may not have.
	if _, err := db.Exec("PRAGMA locking_mode=EXCLUSIVE; PRAGMA journal_mode=DELETE"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), copyCheckTime)
	defer cancel()
	var res string
	err = db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&res)
	if err != nil && ctx.Err() != nil {
		log.Printf("store: the copy is large, so its check stopped after %s; going back to it would check all of it", copyCheckTime)
		return nil
	}
	if err == nil && res != "ok" {
		err = errors.New(res)
	}
	return err
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
