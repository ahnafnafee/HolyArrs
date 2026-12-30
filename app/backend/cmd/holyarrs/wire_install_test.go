package main

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/backups"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/updates"
)

// olderData makes the data a version one change behind this build leaves.
func olderData(t *testing.T, dir string) (reads int) {
	t.Helper()
	all := os.DirFS(filepath.Join("..", "..", "internal", "core", "database", "migrations", "main"))
	files, err := fs.ReadDir(all, ".")
	if err != nil {
		t.Fatal(err)
	}
	older := fstest.MapFS{}
	for _, f := range files[:len(files)-1] {
		b, err := fs.ReadFile(all, f.Name())
		if err != nil {
			t.Fatal(err)
		}
		older[f.Name()] = &fstest.MapFile{Data: b}
	}
	s, err := database.Open(dir, database.Options{MainMigrations: older})
	if err != nil {
		t.Fatal(err)
	}
	// A backup names its update by the version that last ran on the data.
	if err := (&backups.Manager{Store: s, Dir: dir, Version: "0.0.0-older"}).Began(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return dataIn(t, dir)
}

// dataIn is the version of the data in dir.
func dataIn(t *testing.T, dir string) int {
	t.Helper()
	db, err := sql.Open("sqlite", database.FileURI(filepath.Join(dir, database.MainFile))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	v, err := database.SchemaVersion(db)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Going back reads the check's exit code and line from other versions, so
// both stay exactly as every released version answers.
func TestUpdateCheckAnswer(t *testing.T) {
	dir := t.TempDir()
	reads := olderData(t, dir)
	var out bytes.Buffer
	if code := updateCheckCmd([]string{"-config", dir}, &out); code != 0 {
		t.Fatalf("older data: exit %d, %s", code, &out)
	}
	db, err := sql.Open("sqlite", database.FileURI(filepath.Join(dir, database.MainFile)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE schema_migrations SET version = 99999 WHERE version = ?", reads); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	main, _ := database.SchemaVersions()
	want := fmt.Sprintf("holyarrs.db holds data newer than this version knows (99999 > %d)\n", main)
	if code := updateCheckCmd([]string{"-config", dir}, &out); code != 3 || out.String() != want {
		t.Fatalf("newer data: exit %d, %q, want 3, %q", code, &out, want)
	}
}

// The backup made at an update goes back with the program: checked by the
// older version, in place for its start, with the newer data kept.
func TestGoingBackPutsTheDataFromBeforeTheUpdateInPlace(t *testing.T) {
	t.Setenv(secrets.EnvKeyFile, "")
	t.Setenv("HOLYARRS_FROM_VOLUME", "1")
	t.Setenv("HOLYARRS_IMAGE_BIN", "/image/holyarrs")
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, updates.AppFolder), 0o750); err != nil {
		t.Fatal(err)
	}
	reads := olderData(t, dir)
	s, err := database.Open(dir, database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = s.Close()
		}
	}()
	bm := &backups.Manager{Store: s, Dir: dir, Version: version}
	if n, err := bm.AdoptMigrationCopies(); err != nil || n != 1 {
		t.Fatalf("made %d backups at the update: %v", n, err)
	}
	stopped := make(chan struct{})
	uc := &updates.Checker{Store: s, Version: version}
	switching := wireInstaller(config{ConfigDir: dir}, s, uc, bm, func() { close(stopped) })
	uc.Installer.Check = func(_ context.Context, _, in string) error {
		if dataIn(t, in) > reads {
			return &updates.DataTooNew{Main: reads}
		}
		return nil
	}
	ctx := context.Background()
	old, err := uc.Installer.BackNeeds(ctx)
	if err != nil || old == nil {
		t.Fatalf("needs %+v, %v", old, err)
	}
	if backups.Staged(dir) {
		t.Fatal("changed something before the owner agreed")
	}
	if err := uc.Installer.GoBack(ctx, old); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	case <-time.After(30 * time.Second):
		t.Fatalf("never restarted: %+v", uc.Installer.Progress())
	}
	if !switching.Load() {
		t.Fatal("stopped without switching")
	}
	closed = true
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	// The older version's start.
	if ok, err := backups.ApplyStaged(dir); err != nil || !ok {
		t.Fatalf("the older version put nothing in place: %v %v", ok, err)
	}
	if got := dataIn(t, dir); got != reads {
		t.Fatalf("data %d in place, want %d", got, reads)
	}
	kept, _ := filepath.Glob(filepath.Join(dir, "backups", "before-restore-*", database.MainFile))
	if len(kept) != 1 {
		t.Fatalf("the newer data is not kept: %v", kept)
	}
}
