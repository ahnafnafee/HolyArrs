package database

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

var (
	v1 = fstest.MapFS{"0001_a.sql": {Data: []byte("CREATE TABLE a(x);")}}
	v2 = fstest.MapFS{
		"0001_a.sql": {Data: []byte("CREATE TABLE a(x);")},
		"0002_b.sql": {Data: []byte("CREATE TABLE b(y);")},
	}
)

func openAt(t *testing.T, dir string, ms fstest.MapFS) (*Store, error) {
	t.Helper()
	s, err := Open(dir, Options{MainMigrations: ms})
	if err == nil {
		t.Cleanup(func() { _ = s.Close() })
	}
	return s, err
}

func TestNewerDataIsRefused(t *testing.T) {
	dir := t.TempDir()
	s, err := openAt(t, dir, v2)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	_, err = openAt(t, dir, v1)
	var nd *NewerDataError
	if !errors.As(err, &nd) || nd.Have != 2 || nd.Know != 1 {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(err.Error(), "this data is from a newer HolyArrs (schema 2, this build knows 1)") {
		t.Fatalf("message %q", err)
	}
}

func TestPreUpdateBackupIsCheckedAndNamed(t *testing.T) {
	dir := t.TempDir()
	s, err := openAt(t, dir, v1)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	backups := filepath.Join(dir, "backups")
	_ = os.MkdirAll(backups, 0o750)
	stale := filepath.Join(backups, "main-pre-update-0001-to-0002-old.db.partial")
	_ = os.WriteFile(stale, []byte("half"), 0o600)
	if _, err := openAt(t, dir, v2); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("stale .partial left behind")
	}
	got, _ := filepath.Glob(filepath.Join(backups, "main-pre-update-0001-to-0002-*.db"))
	if len(got) != 1 {
		t.Fatalf("backups %v", got)
	}
	sum, err := os.ReadFile(got[0] + ".sha256")
	want, _ := fileSHA256(got[0])
	if err != nil || !strings.HasPrefix(string(sum), want) {
		t.Fatalf("sha256 file %q %v, want %s", sum, err, want)
	}
}

func TestUpdateRefusedWithoutSpace(t *testing.T) {
	dir := t.TempDir()
	s, err := openAt(t, dir, v1)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	old := freeSpace
	freeSpace = func(string) (uint64, error) { return 100 << 20, nil }
	defer func() { freeSpace = old }()
	_, err = openAt(t, dir, v2)
	if !errors.Is(err, ErrNoSpace) || !strings.Contains(err.Error(), "need ") || !strings.Contains(err.Error(), "have 100.0 MB") {
		t.Fatalf("got %v", err)
	}
}

func TestUpdateRefusedAfterThreeFailedBackups(t *testing.T) {
	dir := t.TempDir()
	s, err := openAt(t, dir, v1)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	old, tries := takeBackup, 0
	takeBackup = func(*writer, string, string, int, int) (string, error) {
		tries++
		return "", errors.New("disk said no")
	}
	defer func() { takeBackup = old }()
	_, err = openAt(t, dir, v2)
	if !errors.Is(err, ErrBackup) || tries != 3 {
		t.Fatalf("got %v after %d tries", err, tries)
	}
	takeBackup = old
	s, err = openAt(t, dir, v1)
	if err != nil {
		t.Fatalf("data changed after the refused update: %v", err)
	}
	if v, _ := s.Version(); v != 1 {
		t.Fatalf("version %d, want 1", v)
	}
}

func TestHumanSize(t *testing.T) {
	for n, want := range map[uint64]string{12: "12 B", 200 << 20: "200.0 MB", 3 << 29: "1.5 GB"} {
		if got := humanSize(n); got != want {
			t.Fatalf("%d: %s, want %s", n, got, want)
		}
	}
}

// tinyDisk makes every disk report one byte free.
func tinyDisk(t *testing.T) {
	old := freeSpace
	freeSpace = func(string) (uint64, error) { return 1, nil }
	t.Cleanup(func() { freeSpace = old })
}

func preUpdateCopies(t *testing.T, dir string) []string {
	t.Helper()
	got, _ := filepath.Glob(filepath.Join(dir, "backups", "*-pre-update-*.db"))
	return got
}

// Scenario 1: a fresh install makes no backup and never checks space.
func TestFreshInstallSkipsBackupAndSpace(t *testing.T) {
	tinyDisk(t)
	dir := t.TempDir()
	called := false
	s, err := Open(dir, Options{MainMigrations: v2, OnUpdating: func() { called = true }})
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if n := preUpdateCopies(t, dir); len(n) != 0 || called {
		t.Fatalf("copies %v, updating %v", n, called)
	}
}

// Scenario 2: a restart with nothing to migrate makes no backup and starts
// on a nearly full disk.
func TestRestartWithoutMigrationSkipsBackupAndSpace(t *testing.T) {
	dir := t.TempDir()
	s, err := openAt(t, dir, v2)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	tinyDisk(t)
	called := false
	s, err = Open(dir, Options{MainMigrations: v2, OnUpdating: func() { called = true }})
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if n := preUpdateCopies(t, dir); len(n) != 0 || called {
		t.Fatalf("copies %v, updating %v", n, called)
	}
}

// Scenario 5: a measured shortage refuses and leaves the data byte for
// byte; HOLYARRS_SKIP_SPACE_CHECK=yes lets the update run.
func TestShortDiskRefusesThenSkipEnvRuns(t *testing.T) {
	dir := t.TempDir()
	s, err := openAt(t, dir, v1)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	before, _ := os.ReadFile(filepath.Join(dir, MainFile))
	tinyDisk(t)
	if _, err := openAt(t, dir, v2); !errors.Is(err, ErrNoSpace) {
		t.Fatalf("got %v", err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, MainFile))
	if string(before) != string(after) {
		t.Fatal("the database changed after a refused update")
	}
	t.Setenv(SkipSpaceCheckEnv, "yes")
	s, err = openAt(t, dir, v2)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Version(); v != 2 {
		t.Fatalf("version %d", v)
	}
}

// Scenario 6: free space that cannot be measured only warns.
func TestUnmeasurableSpaceWarnsAndUpdates(t *testing.T) {
	for _, hook := range []string{"freeSpace", "sameVolume"} {
		t.Run(hook, func(t *testing.T) {
			dir := t.TempDir()
			s, err := openAt(t, dir, v1)
			if err != nil {
				t.Fatal(err)
			}
			_ = s.Close()
			oldF, oldS := freeSpace, sameVolume
			defer func() { freeSpace, sameVolume = oldF, oldS }()
			if hook == "freeSpace" {
				freeSpace = func(string) (uint64, error) { return 0, errors.New("not supported") }
			} else {
				sameVolume = func(string, string) (bool, error) { return false, errors.New("not supported") }
			}
			s, err = openAt(t, dir, v2)
			if err != nil {
				t.Fatal(err)
			}
			if v, _ := s.Version(); v != 2 {
				t.Fatalf("version %d", v)
			}
		})
	}
}

// Scenario 7: a migration that fails half way is undone; the pre-update
// copy is there and the error is one a person is shown.
func TestFailedMigrationIsUndone(t *testing.T) {
	dir := t.TempDir()
	s, err := openAt(t, dir, v1)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	bad := fstest.MapFS{
		"0001_a.sql": v2["0001_a.sql"],
		"0002_b.sql": {Data: []byte("CREATE TABLE b(y); INSERT INTO nope VALUES (1);")},
	}
	updating := false
	_, err = Open(dir, Options{MainMigrations: bad, OnUpdating: func() { updating = true }})
	if !errors.Is(err, ErrMigration) || !updating {
		t.Fatalf("got %v (updating %v)", err, updating)
	}
	if n := preUpdateCopies(t, dir); len(n) != 1 {
		t.Fatalf("copies %v", n)
	}
	s, err = openAt(t, dir, v1)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Version(); v != 1 {
		t.Fatalf("version %d", v)
	}
	var n int
	if err := s.main.db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='b'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("table b left behind: %d %v", n, err)
	}
}

// Scenario 12: a backups folder that cannot be made refuses with a clear
// error and leaves the data alone.
func TestUnwritableBackupFolderRefuses(t *testing.T) {
	dir := t.TempDir()
	s, err := openAt(t, dir, v1)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if err := os.WriteFile(filepath.Join(dir, "backups"), []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = openAt(t, dir, v2)
	if !errors.Is(err, ErrBackup) || !strings.Contains(err.Error(), "backups folder") || !strings.Contains(err.Error(), "not changed") {
		t.Fatalf("got %v", err)
	}
	_ = os.Remove(filepath.Join(dir, "backups"))
	s, err = openAt(t, dir, v1)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Version(); v != 1 {
		t.Fatalf("version %d", v)
	}
}

// The copy before an update holds everything saved so far and is one plain
// file, although the data itself uses a write-ahead log.
func TestCopyBeforeUpdateIsOnePlainFile(t *testing.T) {
	for name, opt := range map[string]Options{"wal": {}, "rollback journal": unraidShare()} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			opt.MainMigrations = v1
			s, err := Open(dir, opt)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.main.db.Exec("INSERT INTO a WITH RECURSIVE c(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM c WHERE i < 5000) SELECT i FROM c"); err != nil {
				t.Fatal(err)
			}
			_ = s.Close()
			opt.MainMigrations = v2
			if s, err = Open(dir, opt); err != nil {
				t.Fatal(err)
			}
			_ = s.Close()
			got := preUpdateCopies(t, dir)
			if len(got) != 1 {
				t.Fatalf("copies %v", got)
			}
			db, err := sql.Open("sqlite", fileURI(got[0])+"?mode=ro")
			if err != nil {
				t.Fatal(err)
			}
			var rows, v int
			var mode, sound string
			if err := errors.Join(db.QueryRow("SELECT count(*) FROM a").Scan(&rows), db.QueryRow("SELECT max(version) FROM schema_migrations").Scan(&v),
				db.QueryRow("PRAGMA journal_mode").Scan(&mode), db.QueryRow("PRAGMA integrity_check").Scan(&sound)); err != nil {
				t.Fatal(err)
			}
			_ = db.Close()
			if rows != 5000 || v != 1 || mode != "delete" || sound != "ok" {
				t.Fatalf("%d rows, schema %d, journal %q, check %q", rows, v, mode, sound)
			}
			if err := CheckBackupSum(got[0]); err != nil {
				t.Fatal(err)
			}
			if es, _ := filepath.Glob(filepath.Join(dir, "backups", "*")); len(es) != 2 {
				t.Fatalf("more than the copy and its sha256 file: %v", es)
			}
			if fi, err := os.Stat(got[0]); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0) {
				t.Fatalf("the copy holds password hashes, so it is for the owner only: %v, %v", fi.Mode(), err)
			}
		})
	}
}

// The backups folder may be on a network share, where SQLite has no shared
// memory for a file that says WAL.
func TestCopyCheckNeedsNoSharedMemory(t *testing.T) {
	p := filepath.Join(t.TempDir(), "copy.db")
	db, err := sql.Open("sqlite", fileURI(p))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA journal_mode=WAL; CREATE TABLE a(id INTEGER PRIMARY KEY); INSERT INTO a VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(db.Close(), os.Mkdir(p+"-shm", 0o700)); err != nil {
		t.Fatal(err)
	}
	if err := checkCopy(p); err != nil {
		t.Fatal(err)
	}
}

// Damaged data is refused before any step runs. A copy too large to be checked
// in the time there is does not hold the update up.
func TestUpdateOfDamagedDataIsRefused(t *testing.T) {
	for name, limit := range map[string]time.Duration{"checked": time.Minute, "no time to check": 0} {
		t.Run(name, func(t *testing.T) {
			old := copyCheckTime
			copyCheckTime = limit
			defer func() { copyCheckTime = old }()
			dir := t.TempDir()
			s, err := openAt(t, dir, v1)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.main.db.Exec("INSERT INTO a WITH RECURSIVE c(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM c WHERE i < 5000) SELECT i FROM c"); err != nil {
				t.Fatal(err)
			}
			var page int64
			if err := s.main.db.QueryRow("PRAGMA page_size").Scan(&page); err != nil {
				t.Fatal(err)
			}
			_ = s.Close()
			f, err := os.OpenFile(filepath.Join(dir, MainFile), os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.WriteAt([]byte(strings.Repeat("x", int(page))), 5*page); err != nil {
				t.Fatal(err)
			}
			_ = f.Close()
			_, err = openAt(t, dir, v2)
			if limit == 0 {
				if err != nil {
					t.Fatal(err)
				}
				if got := preUpdateCopies(t, dir); len(got) != 1 {
					t.Fatalf("copies %v", got)
				}
				return
			}
			if !errors.Is(err, ErrBackup) || len(preUpdateCopies(t, dir)) != 0 {
				t.Fatalf("got %v, copies %v", err, preUpdateCopies(t, dir))
			}
			if s, err = openAt(t, dir, v1); err != nil {
				t.Fatal(err)
			}
			if v, _ := s.Version(); v != 1 {
				t.Fatalf("version %d", v)
			}
		})
	}
}

// A copy is the way back from the next update too while HolyArrs has not run
// since: that update was cut off, however far its steps came. Once it has run,
// the next update takes a copy of its own.
func TestCopyIsReusedOnlyUntilTheAppRan(t *testing.T) {
	v3 := fstest.MapFS{"0001_a.sql": v2["0001_a.sql"], "0002_b.sql": v2["0002_b.sql"],
		"0003_c.sql": {Data: []byte("CREATE TABLE c(z);")}}
	noted := func(t *testing.T, s *Store, at time.Time) {
		t.Helper()
		if _, err := s.main.db.Exec(`CREATE TABLE settings(grp, key, value, updated_at);
			INSERT INTO settings VALUES ('this_app', 'app_version', '1.0.0', ?)`, FormatTime(at)); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		since  func(t *testing.T, s *Store, copied string)
		reused bool
	}{
		"cut off":                     {func(*testing.T, *Store, string) {}, true},
		"cut off, last run before it": {func(t *testing.T, s *Store, _ string) { noted(t, s, time.Now().Add(-time.Hour)) }, true},
		"ran": {func(t *testing.T, _ *Store, copied string) {
			if err := MarkUsed(copied, "1.0.0", "1.1.0"); err != nil {
				t.Fatal(err)
			}
		}, false},
		"an older build ran": {func(t *testing.T, s *Store, _ string) { noted(t, s, time.Now().Add(time.Second)) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for _, ms := range []fstest.MapFS{v1, v2} {
				s, err := openAt(t, dir, ms)
				if err != nil {
					t.Fatal(err)
				}
				if got := preUpdateCopies(t, dir); len(got) == 1 {
					c.since(t, s, got[0])
				}
				_ = s.Close()
			}
			s, err := openAt(t, dir, v3)
			if err != nil {
				t.Fatal(err)
			}
			want, from := 2, "0002-to-0003"
			if c.reused {
				want, from = 1, "0001-to-0002"
			}
			got := preUpdateCopies(t, dir)
			if len(got) != want || len(s.CheckedUpdateCopies()) != 1 || !strings.Contains(s.CheckedUpdateCopies()[0], from) {
				t.Fatalf("copies %v, checked %v", got, s.CheckedUpdateCopies())
			}
			for _, p := range got {
				for _, side := range []string{"-wal", "-shm"} {
					if _, err := os.Stat(p + side); !os.IsNotExist(err) {
						t.Fatalf("%s left beside the copy", p+side)
					}
				}
			}
		})
	}
}

// An update that resumes is checked whole: what its steps made before it was
// cut off was not checked then.
func TestResumedUpdateIsCheckedWhole(t *testing.T) {
	dir := t.TempDir()
	s, err := openAt(t, dir, v1)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	steps := fstest.MapFS{"0001_a.sql": v1["0001_a.sql"],
		"0002_b.sql": {Data: []byte("CREATE TABLE b(y); CREATE INDEX b_y ON b(y) WHERE y > 1; INSERT INTO b VALUES (1), (2);")},
		"0003_c.sql": {Data: []byte("INSERT INTO nope VALUES (1);")}}
	if _, err := openAt(t, dir, steps); !errors.Is(err, ErrMigration) {
		t.Fatalf("got %v", err)
	}
	db, err := sql.Open("sqlite", fileURI(filepath.Join(dir, MainFile)))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	// The index now lacks a row its definition covers.
	for _, q := range []string{"PRAGMA writable_schema=ON",
		"UPDATE sqlite_schema SET sql = 'CREATE INDEX b_y ON b(y)' WHERE name = 'b_y'"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()
	steps["0003_c.sql"] = &fstest.MapFile{Data: []byte("CREATE TABLE c(z);")}
	if _, err := openAt(t, dir, steps); !errors.Is(err, ErrCheckFailed) || !strings.Contains(err.Error(), "b_y") {
		t.Fatalf("got %v", err)
	}
}

// The check after an update covers what the steps made or changed.
func TestChangedTables(t *testing.T) {
	s, err := openAt(t, t.TempDir(), fstest.MapFS{"0001_a.sql": {Data: []byte(
		"CREATE TABLE same(x); CREATE TABLE wide(x); CREATE TABLE indexed(x); CREATE TABLE rows_only(x); CREATE TABLE gone(x);")}})
	if err != nil {
		t.Fatal(err)
	}
	before, err := schemaOf(s.main.db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.main.db.Exec(`ALTER TABLE wide ADD COLUMN y; CREATE INDEX i ON indexed(x);
		INSERT INTO rows_only VALUES (1); DROP TABLE gone; CREATE TABLE "odd ""name"(x)`); err != nil {
		t.Fatal(err)
	}
	got, err := changedTables(s.main.db, before)
	if err != nil || strings.Join(got, ",") != `indexed,odd "name,wide` {
		t.Fatalf("%v %v", got, err)
	}
	if res, err := checkChanged(s.main.db, before); err != nil || res != "ok" {
		t.Fatalf("%q %v", res, err)
	}
}
