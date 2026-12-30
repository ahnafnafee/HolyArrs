package updates_test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/updates"
)

func markedDB(t *testing.T, p string, mark int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", database.FileURI(p))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(fmt.Sprintf("CREATE TABLE t(x); PRAGMA user_version = %d", mark)); err != nil {
		t.Fatal(err)
	}
}

// The launcher's own copy goes back only when the version being left never
// worked on the data, the owner chose it, or there is no backup to ask about.
func TestLaunchAsksWhenTheDataWasWorkedOn(t *testing.T) {
	for name, c := range map[string]struct {
		copied, now    int
		backup, chosen bool
		restored       bool
	}{
		"never worked":           {7, 7, true, false, true},
		"worked":                 {7, 8, true, false, false},
		"worked, no backup":      {7, 8, false, false, true},
		"worked, owner chose":    {7, 8, true, true, true},
		"copy from before marks": {0, 8, true, false, false},
		"no marks at all":        {0, 0, true, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			v := newVolume(t)
			in := v.install("1.2.0", "migrating program")
			in.Migrates = true
			v.set("current.json", in)
			markedDB(t, filepath.Join(v.cfg, database.MainFile), c.now)
			markedDB(t, v.app(filepath.Join("dbcopy", database.MainFile)), c.copied)
			writeFile(t, v.app(filepath.Join("dbcopy", "for")), "1.2.0")
			if c.backup {
				writeFile(t, filepath.Join(v.cfg, "backups", "main-pre-update-0001-to-0002-20261116T120000.000Z.db"), "x")
			}
			l := v.launcher()
			if _, ok := l.Pick(); !ok {
				t.Fatal("first start should run")
			}
			if c.chosen {
				v.set("go-back.json", updates.Installed{Version: "1.2.0"})
			}
			if _, ok := l.Pick(); ok {
				t.Fatal("second start of a migrating release should go back")
			}
			kept, _ := filepath.Glob(filepath.Join(v.cfg, "backups", "before-restore-*", database.MainFile))
			if (len(kept) == 1) != c.restored {
				t.Fatalf("restored %v, want %v", len(kept) == 1, c.restored)
			}
		})
	}
}
