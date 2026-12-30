package backups

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// updatedTwice is a config folder updated 1.0.0 -> 1.1.0 -> 1.2.0, each time
// changing the data (from this build's version to 9998, then to 9999).
func updatedTwice(t *testing.T) *Manager {
	t.Helper()
	t.Setenv(secrets.EnvKeyFile, "")
	dir := t.TempDir()
	base := os.DirFS(filepath.Join("..", "core", "database", "migrations", "main"))
	mig := fstest.MapFS{}
	es, err := fs.ReadDir(base, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		b, _ := fs.ReadFile(base, e.Name())
		mig[e.Name()] = &fstest.MapFile{Data: b}
	}
	var m *Manager
	for _, step := range []struct{ version, change string }{{"1.0.0", ""}, {"1.1.0", "9998_one.sql"}, {"1.2.0", "9999_two.sql"}} {
		if step.change != "" {
			mig[step.change] = &fstest.MapFile{Data: []byte("CREATE TABLE t" + step.change[:4] + "(x);")}
		}
		s, err := database.Open(dir, database.Options{MainMigrations: mig})
		if err != nil {
			t.Fatal(err)
		}
		m = &Manager{Store: s, Dir: dir, Version: step.version}
		if _, err := m.AdoptMigrationCopies(); err != nil {
			t.Fatal(err)
		}
		if err := m.AfterStart(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func TestPreUpdateForPicksWhatTheVersionReads(t *testing.T) {
	m := updatedTwice(t)
	main, _ := database.SchemaVersions()
	for _, c := range []struct {
		name         string
		main, events int
		want         int // the data's version in the backup, 0: none
	}{
		{"one update back", 9998, 0, 9998},
		{"in between", 9997, 0, main},
		{"two updates back", main, 0, main},
		{"further back than any backup", main - 1, 0, 0},
		{"events data no backup holds", 0, 1, 0},
		{"it did not say", 0, 0, 9998},
	} {
		b, err := m.PreUpdateFor(c.main, c.events)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got := 0
		if b != nil {
			meta, _ := readMeta(b.Path)
			got = meta.SchemaMain
		}
		if got != c.want {
			t.Errorf("%s: picked the backup of %d, want %d", c.name, got, c.want)
		}
	}
}

// The copy of the latest update may still wait to become a backup: an older
// backup must not go back in its place.
func TestPreUpdateForWaitsForTheLatestCopy(t *testing.T) {
	m := updatedTwice(t)
	main, _ := database.SchemaVersions()
	made, err := m.PreUpdateFor(main, 0)
	if err != nil || made == nil {
		t.Fatalf("no backup: %v", err)
	}
	for _, c := range []struct {
		name  string
		at    time.Time
		reads int
		wait  bool
	}{
		{"made after that backup", made.CreatedAt.Add(time.Millisecond), main, true},
		{"with no backup it reads", made.CreatedAt, main - 1, true},
		{"the one that backup was made from", made.CreatedAt, main, false},
		{"left over from an earlier update", made.CreatedAt.Add(-24 * time.Hour), main, false},
	} {
		raw := filepath.Join(m.backupDir(), "main-pre-update-9998-to-9999-"+c.at.UTC().Format(stampLayout)+".db")
		if err := os.WriteFile(raw, []byte("a copy"), 0o600); err != nil {
			t.Fatal(err)
		}
		b, err := m.PreUpdateFor(c.reads, 0)
		if errors.Is(err, errCopyNotReady) != c.wait || (!c.wait && (err != nil || b == nil || b.Name != made.Name)) {
			t.Errorf("%s: picked %+v, %v", c.name, b, err)
		}
		if err := os.Remove(raw); err != nil {
			t.Fatal(err)
		}
	}
}

// A backup is staged only when the version it is for reads it, and a restore
// that already waited stays when it does not.
func TestStageForAsksTheVersion(t *testing.T) {
	m := updatedTwice(t)
	main, _ := database.SchemaVersions()
	b, err := m.PreUpdateFor(main, 0)
	if err != nil || b == nil {
		t.Fatalf("no backup: %v", err)
	}
	no := errors.New("no")
	if err := m.StageFor(b.Name, func(string) error { return no }); !errors.Is(err, no) || Staged(m.Dir) {
		t.Fatalf("staged %v after a no: %v", Staged(m.Dir), err)
	}
	asked := ""
	if err := m.StageFor(b.Name, func(dir string) error {
		asked = dir
		_, err := os.Stat(filepath.Join(dir, database.MainFile))
		return err
	}); err != nil || !Staged(m.Dir) {
		t.Fatalf("staged %v: %v", Staged(m.Dir), err)
	}
	if asked == "" {
		t.Fatal("never asked")
	}
	if err := m.StageFor(b.Name, func(string) error { return no }); !errors.Is(err, no) || !Staged(m.Dir) {
		t.Fatalf("lost the restore that waited: %v", err)
	}
}

// An update that changed only the events database can be left too.
func TestStageForTakesABackupOfOnlyEvents(t *testing.T) {
	dir := t.TempDir()
	startAt(t, dir, "1.0.0", 1)
	m := startAt(t, dir, "1.1.0", 2)
	m.CheckKey = func(string) error { return errors.New("there is no main database to check") }
	b, err := m.PreUpdateFor(0, 1)
	if err != nil || b == nil {
		t.Fatalf("no backup: %v", err)
	}
	if err := m.StageFor(b.Name, func(string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if ok, err := ApplyStaged(dir); err != nil || !ok {
		t.Fatalf("not put in place: %v %v", ok, err)
	}
	s, err := database.Open(dir, database.Options{EventsMigrations: events(1)})
	if err != nil {
		t.Fatalf("the older version cannot open it: %v", err)
	}
	_ = s.Close()
}
