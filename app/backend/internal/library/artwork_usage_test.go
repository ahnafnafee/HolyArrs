package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestArtworkUsageAndClear(t *testing.T) {
	dir := t.TempDir()
	c := &ArtworkCache{Dir: dir}
	name := func(c string) string { return strings.Repeat(c, 40) + ".jpg" }
	write := func(n string, age time.Duration) {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, make([]byte, 100), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		_ = os.Chtimes(p, at, at)
	}
	write(name("a"), 10*24*time.Hour)
	write(name("b"), time.Hour)
	write(name("p"), time.Hour)
	write(keepName(name("p")), time.Hour)
	if f, b := c.Usage(); f != 2 || b != 200 {
		t.Fatalf("usage = %d files %d bytes", f, b)
	}
	if f, _ := c.Clear(time.Now().Add(-24 * time.Hour)); f != 1 {
		t.Fatalf("cleared %d of the last day", f)
	}
	if _, err := os.Stat(filepath.Join(dir, name("a"))); err != nil {
		t.Fatal("the older picture must stay")
	}
	if f, _ := c.Clear(time.Time{}); f != 1 {
		t.Fatalf("wipe cleared %d", f)
	}
	if _, err := os.Stat(filepath.Join(dir, name("p"))); err != nil {
		t.Fatal("a plugin's picture must never be wiped")
	}
}
