package database

import (
	"bytes"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// An update of existing data says in the log what it is doing (#1324); new
// data says nothing.
func TestUpdateIsLogged(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	step := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	old := fstest.MapFS{"0001_a.sql": step("CREATE TABLE a(x);")}
	next := fstest.MapFS{
		"0001_a.sql": old["0001_a.sql"],
		"0002_b.sql": step("CREATE TABLE b(x);"),
		"0003_c.sql": step("CREATE TABLE c(x);"),
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "main.db")
	run := func(src fs.FS) string {
		t.Helper()
		buf.Reset()
		w, err := newWriter(path, 2000, time.Minute, false)
		if err != nil {
			t.Fatal(err)
		}
		defer w.close()
		ms, cur, err := plan(w, src, "main")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := migrate(w, path, ms, cur, filepath.Join(dir, "backups"), "main", nil); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	if got := run(old); strings.Contains(got, "updating") {
		t.Fatalf("new data logged an update:\n%s", got)
	}
	got := run(next)
	rest := got
	for _, want := range []string{
		"store: updating main data from 0001 to 0003 (2 steps)",
		"store: backing up main data first",
		"store: main update step 1 of 2: 0002_b.sql",
		"store: main update step 2 of 2: 0003_c.sql",
		"store: checking main data after the update",
		"store: main data updated to 0003 in ",
	} {
		i := strings.Index(rest, want)
		if i < 0 {
			t.Fatalf("missing, or out of order: %q in\n%s", want, got)
		}
		rest = rest[i+len(want):]
	}
}
