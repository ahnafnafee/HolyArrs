package backups

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// keepAnswers puts 2 MB of kept answers in the database and lets a backup leave
// out that little.
func keepAnswers(t *testing.T, s *database.Store) {
	t.Helper()
	old := dropAnswersMin
	dropAnswersMin = 1 << 20
	t.Cleanup(func() { dropAnswersMin = old })
	body := make([]byte, 20000)
	for i := range 100 {
		_, _ = rand.Read(body)
		if err := (metadata.LookupCache{Store: s}).Put(t.Context(), fmt.Sprintf("details|movie|%d", i), body, time.Now(), time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
}

// tables is every table of the database file at path, with a hash of its rows.
func tables(t *testing.T, path string) map[string]string {
	t.Helper()
	db, err := sql.Open("sqlite", database.FileURI(path)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	list := func(q string) (out []string) {
		rows, err := db.Query(q)
		if err != nil {
			t.Fatal(q, err)
		}
		defer rows.Close()
		cols, _ := rows.Columns()
		vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		for rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			out = append(out, fmt.Sprintf("%v", vals))
		}
		return out
	}
	out := map[string]string{"(schema)": strings.Join(list("SELECT type, name, sql FROM sqlite_schema ORDER BY 1, 2"), "\n")}
	for _, n := range list("SELECT name FROM sqlite_schema WHERE type = 'table'") {
		n = strings.Trim(n, "[]")
		sum := sha256.Sum256([]byte(strings.Join(list(`SELECT * FROM "`+n+`"`), "\n")))
		out[n] = hex.EncodeToString(sum[:])
	}
	return out
}

func unzipped(t *testing.T, z string) string {
	t.Helper()
	dir := t.TempDir()
	unzipTo(t, z, dir)
	return filepath.Join(dir, database.MainFile)
}

// sameButAnswers says a backup holds everything but the kept answers.
func sameButAnswers(t *testing.T, want map[string]string, z string) {
	t.Helper()
	p := unzipped(t, z)
	if n := metadata.AnswerBytes(t.Context(), p); n != 0 {
		t.Fatalf("%d bytes of answers in the backup", n)
	}
	if err := integrity(p); err != nil {
		t.Fatal(err)
	}
	got := tables(t, p)
	if len(got) != len(want) || len(got) < 50 {
		t.Fatalf("%d tables, want %d", len(got), len(want))
	}
	for n := range want {
		if n != "lookup_cache" && got[n] != want[n] {
			t.Errorf("%s is not the same in the backup", n)
		}
	}
	if fi, _ := os.Stat(p); fi.Size() > 2<<20 {
		t.Errorf("the backup unpacks to %d bytes", fi.Size())
	}
}

func TestBackupLeavesTheAnswersOut(t *testing.T) {
	for _, kind := range []string{KindManual, KindScheduled, KindUpdate} {
		t.Run(kind, func(t *testing.T) {
			m, s, _, dir := setup(t)
			keepAnswers(t, s)
			want := tables(t, filepath.Join(dir, database.MainFile))
			b, err := m.Create(t.Context(), kind)
			if err != nil {
				t.Fatal(err)
			}
			sameButAnswers(t, want, b.Path)
			if n := metadata.AnswerBytes(t.Context(), filepath.Join(dir, database.MainFile)); n < 2000000 {
				t.Fatalf("the answers in use went too: %d bytes left", n)
			}
			if left, _ := filepath.Glob(filepath.Join(dir, ".backup-*")); len(left) != 0 {
				t.Fatalf("left behind: %v", left)
			}
		})
	}
}

// On an Unraid user share the copy is made page by page, not written anew.
func TestBackupOnAnUnraidShareLeavesTheAnswersOut(t *testing.T) {
	dir := t.TempDir()
	s, err := database.Open(dir, database.Options{
		NetworkShare: func(string) (bool, string, error) { return true, "fuse", nil },
		MountType:    func(string) string { return "fuse.shfs" }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !s.RollbackJournal() {
		t.Fatal("not in the mode of an Unraid share")
	}
	keepAnswers(t, s)
	want := tables(t, filepath.Join(dir, database.MainFile))
	b, err := (&Manager{Store: s, Dir: dir, Version: "1.2.3"}).Create(t.Context(), KindManual)
	if err != nil {
		t.Fatal(err)
	}
	sameButAnswers(t, want, b.Path)
}

func TestCopyBeforeAnUpdateLeavesTheAnswersOut(t *testing.T) {
	for name, c := range map[string]struct {
		open  bool  // HolyArrs runs
		room  int64 // free on the disk
		smart bool  // the answers are left out
	}{"running": {true, 1 << 40, true}, "little room": {true, unpackHeadroom, false}, "stopped": {false, 1 << 40, false}} {
		t.Run(name, func(t *testing.T) {
			m, s, _, dir := setup(t)
			if err := m.Run(t.Context()); err != nil {
				t.Fatal(err)
			}
			keepAnswers(t, s)
			src, _, err := s.Snapshot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			want := tables(t, src)
			raw := filepath.Join(m.backupDir(), "main-pre-update-0001-to-0002-20261023T030000.000Z.db")
			if err := os.Rename(src, raw); err != nil {
				t.Fatal(err)
			}
			next := &Manager{Dir: dir, Version: "1.2.4", FreeSpace: func(string) int64 { return c.room }}
			if c.open {
				next.Store = s
			}
			if n, err := next.adopt(t.Context()); err != nil || n != 1 {
				t.Fatalf("adopted %d, %v", n, err)
			}
			b, err := next.NewestPreUpdate()
			if err != nil {
				t.Fatal(err)
			}
			if c.smart {
				sameButAnswers(t, want, b.Path)
			} else if metadata.AnswerBytes(t.Context(), unzipped(t, b.Path)) < 2000000 {
				t.Fatal("the copy should go in as it is")
			}
			if left, _ := filepath.Glob(filepath.Join(dir, ".backup-*")); len(left) != 0 || fileExists(raw) {
				t.Fatalf("left behind: %v, copy %v", left, fileExists(raw))
			}
		})
	}
}

// A stop while the answers are taken out leaves the copy that is the way back.
func TestAStopWhileTheAnswersAreTakenOut(t *testing.T) {
	m, s, _, dir := setup(t)
	keepAnswers(t, s)
	src, _, err := s.Snapshot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(src)
	ctx, stop := context.WithCancel(t.Context())
	m.FreeSpace = func(string) int64 { stop(); return 1 << 40 } // asked right before the second copy is made
	files := map[string]string{database.MainFile: src}
	m.withoutAnswers(ctx, files)()
	after, _ := os.ReadFile(src)
	if files[database.MainFile] != src || string(before) != string(after) {
		t.Fatal("the copy was changed")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".backup-*")); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}
