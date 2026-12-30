package backups

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The first turn of the loop finishes what an update left to do; later turns
// do not make those backups again.
func TestRunFinishesTheUpdateBackupsOnce(t *testing.T) {
	m, _, _, _ := setup(t)
	ctx := context.Background()
	if err := m.AfterStart(ctx); err != nil {
		t.Fatal(err)
	}
	m.Version = "1.2.4"
	for range 2 {
		if err := m.Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if kept(t, m, KindUpdate) != 1 || !m.Passed() {
		t.Fatalf("update backups %d, passed %v", kept(t, m, KindUpdate), m.Passed())
	}
}

// builtIn is one database's built-in steps plus extra ones (name: SQL).
func builtIn(t *testing.T, dir string, extra map[string]string) fstest.MapFS {
	t.Helper()
	ms, err := database.EmbeddedMigrations(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := fstest.MapFS{}
	for _, m := range ms {
		out[m.Name] = &fstest.MapFile{Data: []byte(m.SQL)}
	}
	for n, q := range extra {
		out[n] = &fstest.MapFile{Data: []byte(q)}
	}
	return out
}

func write(t *testing.T, s *database.Store, main, events string) {
	t.Helper()
	ctx := t.Context()
	if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(main); return err }); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteEvents(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(events); return err }); err != nil {
		t.Fatal(err)
	}
}

func rowsIn(t *testing.T, dir, file, table string) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, file))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var got sql.NullString
	if err := db.QueryRow("SELECT group_concat(v) FROM " + table).Scan(&got); err != nil {
		t.Fatalf("%s in %s: %v", table, file, err)
	}
	return got.String
}

// openData opens the config folder with extra steps for each database.
func openData(t *testing.T, dir string, main, events map[string]string) *database.Store {
	t.Helper()
	if _, err := CleanLeftovers(dir); err != nil {
		t.Fatal(err)
	}
	s, err := database.Open(dir, database.Options{
		MainMigrations:   builtIn(t, "migrations/main", main),
		EventsMigrations: builtIn(t, "migrations/events", events)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// start is openData up to where version v serves.
func start(t *testing.T, dir, v string, main, events map[string]string) (*Manager, *database.Store) {
	t.Helper()
	s := openData(t, dir, main, events)
	m := &Manager{Store: s, Dir: dir, Version: v}
	if err := m.Began(t.Context()); err != nil {
		t.Fatal(err)
	}
	return m, s
}

// waysBack describes every pre-update backup, oldest first: the versions, the
// rows of the seen table in each database, and that no raw copy is left.
func waysBack(t *testing.T, m *Manager) []string {
	t.Helper()
	if raws, _ := filepath.Glob(filepath.Join(m.backupDir(), "*.db*")); len(raws) != 0 {
		t.Fatalf("copies left: %v", raws)
	}
	all, err := m.List()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, b := range all {
		if b.Kind != KindPreUpdate {
			continue
		}
		dir := t.TempDir()
		unzipTo(t, b.Path, dir)
		got := b.FromVersion + " to " + b.ToVersion + ":"
		for _, file := range []string{database.MainFile, database.EventsFile} {
			if fileExists(filepath.Join(dir, file)) {
				got += " " + rowsIn(t, dir, file, "seen")
			} else {
				got += " none"
			}
		}
		out = append([]string{got}, out...)
	}
	return out
}

var (
	oneStep  = map[string]string{"9001_mark.sql": "CREATE TABLE one(v)"}
	twoSteps = map[string]string{"9001_mark.sql": "CREATE TABLE one(v)", "9002_mark.sql": "CREATE TABLE two(v)"}
)

// HolyArrs stops while the copies of an update are still being made into a
// backup, and the next start is a second update. Each update keeps its own
// way back, once: main and events from the same moment, with everything
// written up to it.
func TestKilledUpdateBackupThenASecondUpdate(t *testing.T) {
	// zipped makes the backup and puts back the copies keep names, as if
	// HolyArrs stopped before it had removed them.
	zipped := func(keep string) func(t *testing.T, m *Manager) {
		return func(t *testing.T, m *Manager) {
			raws, _ := filepath.Glob(filepath.Join(m.backupDir(), keep+"-pre-update-*.db*"))
			saved := map[string][]byte{}
			for _, p := range raws {
				saved[p], _ = os.ReadFile(p)
			}
			if _, err := m.AdoptMigrationCopies(); err != nil {
				t.Fatal(err)
			}
			for p, b := range saved {
				if err := os.WriteFile(p, b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for name, killed := range map[string]func(t *testing.T, m *Manager){
		"before it began": func(*testing.T, *Manager) {},
		"half way": func(t *testing.T, m *Manager) {
			p := filepath.Join(m.backupDir(), fileName(KindPreUpdate, m.now())+".part")
			if err := os.WriteFile(p, []byte("half a zip"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"zip done, no copy removed":  zipped("*"),
		"zip done, one copy removed": zipped("main"),
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			m, s := start(t, dir, "1.0.0", nil, nil)
			if err := m.Run(t.Context()); err != nil {
				t.Fatal(err)
			}
			write(t, s, "CREATE TABLE seen(v); INSERT INTO seen VALUES ('a')", "CREATE TABLE seen(v); INSERT INTO seen VALUES ('a')")
			_ = s.Close()

			// The first update changes both databases and serves for a while.
			m, s = start(t, dir, "1.1.0", oneStep, oneStep)
			write(t, s, "INSERT INTO seen VALUES ('b')", "INSERT INTO seen VALUES ('b')")
			killed(t, m)
			_ = s.Close()

			// The second one changes main only.
			m, s = start(t, dir, "1.2.0", twoSteps, oneStep)
			write(t, s, "INSERT INTO seen VALUES ('c')", "INSERT INTO seen VALUES ('c')")
			if err := m.Run(t.Context()); err != nil {
				t.Fatal(err)
			}
			_ = s.Close()

			got := strings.Join(waysBack(t, m), "; ")
			if got != "1.0.0 to 1.1.0: a a; 1.1.0 to 1.2.0: a,b none" {
				t.Fatalf("ways back: %s", got)
			}
			if n := kept(t, m, KindUpdate); n != 1 {
				t.Fatalf("update backups %d", n)
			}
		})
	}
}

// An update is cut off before HolyArrs serves, and the next start is a newer
// version still. Its way back is the data from before the first of the two, in
// one backup: going back needs both databases from the same moment.
func TestUpdateCutOffThenANewerVersion(t *testing.T) {
	for name, events := range map[string]map[string]string{
		"main done, events not begun": nil,
		"both done":                   oneStep,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			_, s := start(t, dir, "1.0.0", nil, nil)
			write(t, s, "CREATE TABLE seen(v); INSERT INTO seen VALUES ('a')", "CREATE TABLE seen(v); INSERT INTO seen VALUES ('a')")
			_ = s.Close()
			_ = openData(t, dir, oneStep, events).Close()
			m, _ := start(t, dir, "1.2.0", twoSteps, twoSteps)
			if err := m.Run(t.Context()); err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(waysBack(t, m), "; "); got != "1.0.0 to 1.2.0: a a" {
				t.Fatalf("ways back: %s", got)
			}
		})
	}
}

// The copies of one update make one backup, whatever the clock did between
// them, and never go together with those of another.
func TestCopiesOfOneUpdateMakeOneBackup(t *testing.T) {
	s := openData(t, t.TempDir(), nil, nil)
	src, _, err := s.Snapshot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(db)
	for name, c := range map[string]struct {
		copies []string // label, hour, versions
		want   string
	}{
		"clock went back":           {[]string{"events 10 1.0 > 1.1", "main 11 1.0 > 1.1"}, "events+main 1.0 to 1.1"},
		"two updates":               {[]string{"main 10 1.0 > 1.1", "events 11 1.0 > 1.1", "main 12 1.1 > 1.2"}, "events+main 1.0 to 1.1; main 1.1 to 1.2"},
		"the second only events":    {[]string{"main 10 1.0 > 1.1", "events 11 1.1 > 1.2"}, "main 1.0 to 1.1; events 1.1 to 1.2"},
		"the second noted, one not": {[]string{"main 10 1.0 > 1.1", "events 11 1.0 > 1.2"}, "events+main 1.0 to 1.1"},
		"version before not known":  {[]string{"main 10  > 1.1", "events 11  > 1.1"}, "events+main  to "},
		"an older build's":          {[]string{"main 10", "events 11"}, "events+main  to "},
		"more of an older build's":  {[]string{"main 10", "main 11", "events 12"}, "main  to ; events+main  to "},
	} {
		t.Run(name, func(t *testing.T) {
			m := &Manager{Dir: t.TempDir(), Version: "9.9.9"}
			if err := os.MkdirAll(m.backupDir(), 0o750); err != nil {
				t.Fatal(err)
			}
			for _, x := range c.copies {
				f := strings.SplitN(x, " ", 3)
				p := filepath.Join(m.backupDir(), f[0]+"-pre-update-0001-to-0002-20261023T"+f[1]+"0000.000Z.db")
				if err := errors.Join(os.WriteFile(p, db, 0o600), os.WriteFile(p+".sha256", []byte(hex.EncodeToString(sum[:])+"  x\n"), 0o600)); err != nil {
					t.Fatal(err)
				}
				if len(f) == 3 {
					from, to, _ := strings.Cut(f[2], " > ")
					if err := database.MarkUsed(p, strings.TrimPrefix(from, "> "), strings.TrimPrefix(to, "> ")); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := m.AdoptMigrationCopies(); err != nil {
				t.Fatal(err)
			}
			all, err := m.List()
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, b := range all {
				var in []string
				for _, n := range names(t, b.Path) {
					if base, ok := map[string]string{database.MainFile: "main", database.EventsFile: "events"}[n]; ok {
						in = append(in, base)
					}
				}
				got = append([]string{strings.Join(in, "+") + " " + b.FromVersion + " to " + b.ToVersion}, got...)
			}
			if s := strings.Join(got, "; "); s != c.want {
				t.Fatalf("backups %q, want %q", s, c.want)
			}
		})
	}
}

// Going back by command makes the copy into a backup itself. A try that was
// stopped half way is no obstacle to the next one.
func TestAHalfMadeBackupIsMadeAgain(t *testing.T) {
	dir := t.TempDir()
	_, s := start(t, dir, "1.0.0", nil, nil)
	_ = s.Close()
	m, s := start(t, dir, "1.1.0", oneStep, nil)
	_ = s.Close()
	raws, _ := filepath.Glob(filepath.Join(m.backupDir(), "main-pre-update-*.db"))
	if len(raws) != 1 {
		t.Fatalf("copies %v", raws)
	}
	at, err := time.Parse(stampLayout, migrationCopyRx.FindStringSubmatch(filepath.Base(raws[0]))[5])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.backupDir(), fileName(KindPreUpdate, at)+".part"), []byte("half a zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	bm, unlock, err := OpenDir(dir, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if n := kept(t, bm, KindPreUpdate); n != 1 {
		t.Fatalf("backups %d", n)
	}
	if left, _ := filepath.Glob(filepath.Join(m.backupDir(), "*.part")); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

// The room is measured where each file goes: the copy's zip in the backups
// folder, which can be a disk of its own, and other backups in the config
// folder first.
func TestRoomIsMeasuredWhereTheBackupGoes(t *testing.T) {
	for name, c := range map[string]struct {
		full string // the folder whose disk is full
		made int
		says string
	}{"config folder": {".", 1, "config folder"}, "backups folder": {"backups", 0, "backups folder"}} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			_, s := start(t, dir, "1.0.0", nil, nil)
			_ = s.Close()
			m, _ := start(t, dir, "1.1.0", oneStep, nil)
			m.FreeSpace = func(d string) int64 {
				if filepath.Clean(d) == filepath.Join(dir, c.full) {
					return 1024
				}
				return 1 << 40
			}
			err := m.settle(t.Context())
			if err == nil || !strings.Contains(err.Error(), "the disk that holds the "+c.says) {
				t.Fatalf("said %v", err)
			}
			if n := kept(t, m, KindPreUpdate); n != c.made {
				t.Fatalf("pre-update backups %d, want %d", n, c.made)
			}
		})
	}
}

// The database is busy just when the update backup is done, so its note cannot
// be taken away. The backup is there: that is no error, and it is not made
// again on every turn.
func TestABusyDatabaseDoesNotMakeTheUpdateBackupAgain(t *testing.T) {
	m, _, _, dir := setup(t)
	ctx := t.Context()
	if err := m.AfterStart(ctx); err != nil {
		t.Fatal(err)
	}
	m.Version = "1.2.4"
	if err := m.Began(ctx); err != nil {
		t.Fatal(err)
	}
	other, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, database.MainFile))+"?_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	tx, err := other.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	made := func() []string {
		zips, _ := filepath.Glob(filepath.Join(m.backupDir(), "holyarrs-backup-update-*.zip"))
		return zips
	}
	if err := m.Run(ctx); err != nil || len(made()) != 1 {
		t.Fatalf("error %v, update backups %v", err, made())
	}
	first := made()[0]
	_ = tx.Rollback()
	m.Now = func() time.Time { return time.Date(2026, 10, 13, 3, 10, 0, 0, time.UTC) }
	if err := m.Run(ctx); err != nil || len(made()) != 1 || made()[0] != first {
		t.Fatalf("error %v, made again: %v, first %s", err, made(), first)
	}
}

// The copy this start made was read in full for its checksum a moment before,
// so only one from an earlier start is read again.
func TestOnlyAnEarlierCopyIsReadAgain(t *testing.T) {
	for name, c := range map[string]struct{ again, backups int }{"made by this start": {1, 1}, "from an earlier start": {2, 0}} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			_, s := start(t, dir, "1.0.0", nil, nil)
			_ = s.Close()
			var m *Manager
			for range c.again {
				if s != nil {
					_ = s.Close()
				}
				m, s = start(t, dir, "1.1.0", oneStep, nil)
			}
			sums, _ := filepath.Glob(filepath.Join(m.backupDir(), "main-pre-update-*.db.sha256"))
			if len(sums) != 1 {
				t.Fatalf("copies %v", sums)
			}
			if err := os.WriteFile(sums[0], []byte(strings.Repeat("0", 64)+"  x\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := m.Run(t.Context()); err != nil {
				t.Fatal(err)
			}
			if n := kept(t, m, KindPreUpdate); n != c.backups {
				t.Fatalf("made into a backup: %d, want %d", n, c.backups)
			}
		})
	}
}

func unzipTo(t *testing.T, z, dir string) {
	t.Helper()
	r, err := zip.OpenReader(z)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := os.CopyFS(dir, r); err != nil {
		t.Fatal(err)
	}
}

// An update that fails at its first step leaves its copy behind. The older
// build then runs on the same data, so the next try takes a new copy.
func TestCopyFromAFailedUpdateIsNotReusedOnceTheAppRan(t *testing.T) {
	dir := t.TempDir()
	ctx := t.Context()
	open := func(extra map[string]string) (*database.Store, error) {
		return database.Open(dir, database.Options{MainMigrations: builtIn(t, "migrations/main", extra)})
	}
	s, err := open(nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if _, err := open(map[string]string{"9001_bad.sql": "INSERT INTO nope VALUES (1)"}); err == nil {
		t.Fatal("the bad update ran")
	}
	if s, err = open(nil); err != nil {
		t.Fatal(err)
	}
	if err := (&Manager{Store: s, Dir: dir, Version: "1.0.0"}).Began(ctx); err != nil {
		t.Fatal(err)
	}
	write(t, s, "CREATE TABLE seen(v); INSERT INTO seen VALUES ('later')", "SELECT 1")
	_ = s.Close()
	if s, err = open(map[string]string{"9001_good.sql": "CREATE TABLE good(v)"}); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got := s.CheckedUpdateCopies()
	if len(got) != 1 {
		t.Fatalf("copies %v", got)
	}
	if v := rowsIn(t, filepath.Dir(got[0]), filepath.Base(got[0]), "seen"); v != "later" {
		t.Fatalf("the copy holds %q", v)
	}
}

// The app serves while these backups are made, so they never fill its disk.
// The copy stays as it is and everything is made once there is room.
func TestRunWaitsForRoom(t *testing.T) {
	for preset, updates := range map[Preset]int{Balanced: 1, Off: 0} {
		t.Run(string(preset), func(t *testing.T) {
			m, s, _, _ := setup(t)
			ctx := t.Context()
			if err := m.Run(ctx); err != nil {
				t.Fatal(err)
			}
			if err := m.SetPreset(ctx, preset, domain.System); err != nil {
				t.Fatal(err)
			}
			src, _, err := s.Snapshot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			raw := filepath.Join(m.backupDir(), "main-pre-update-0001-to-0002-20261023T030000.000Z.db")
			if err := os.MkdirAll(m.backupDir(), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(src, raw); err != nil {
				t.Fatal(err)
			}
			m = &Manager{Store: s, Dir: m.Dir, Version: "1.2.4", FreeSpace: func(string) int64 { return 1024 }}
			if err := m.Run(ctx); err == nil {
				t.Fatal("no error without room")
			}
			if _, _, last, _ := m.State(ctx); !strings.Contains(last, "Not enough free space") {
				t.Fatalf("health is told %q", last)
			}
			if !fileExists(raw) || kept(t, m, KindPreUpdate)+kept(t, m, KindUpdate) != 0 {
				t.Fatal("the copy should wait as it is")
			}
			m.FreeSpace = nil
			if err := m.Run(ctx); err != nil {
				t.Fatal(err)
			}
			if fileExists(raw) || kept(t, m, KindPreUpdate) != 1 || kept(t, m, KindUpdate) != updates {
				t.Fatal("not made once there was room")
			}
		})
	}
}
