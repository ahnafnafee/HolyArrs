package importer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestScanByHandSkipCallback(t *testing.T) {
	w := showSetup(t, []int{2})
	ctx := context.Background()
	drop := t.TempDir()
	skipFile := filepath.Join(drop, "skip-"+ep(1))
	keepFile := filepath.Join(drop, "keep-"+ep(2))
	write(t, skipFile, 2048)
	write(t, keepFile, 2048)
	if _, err := SaveWatchFolders(ctx, w.s, []string{drop}, domain.System); err != nil {
		t.Fatal(err)
	}
	im := &Importer{Store: w.s}
	var seen []string
	scan, err := im.scanByHand(ctx, drop, func(p string, _ os.FileInfo) bool {
		seen = append(seen, p)
		return p == skipFile
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 {
		t.Fatalf("expected skip callback to see 2 files, saw %d", len(seen))
	}
	if len(scan.Files) != 1 || scan.Files[0].Path != keepFile {
		t.Fatalf("expected only %s, got %+v", keepFile, scan.Files)
	}
}

// Files a pass left alone, or that are still being copied, do not use up
// what one scan may list: a new file after them is still imported.
func TestWatchPassReachesFilesPastTheCap(t *testing.T) {
	w := showSetup(t, nil)
	ctx := context.Background()
	drop := t.TempDir()
	old := time.Now().Add(-time.Hour)
	for i := range ByHandMax + 5 {
		p := filepath.Join(drop, "a", fmt.Sprintf("Unknown Thing %04d.mkv", i))
		write(t, p, 1)
		if i > 0 { // the first one is still being copied
			_ = os.Chtimes(p, old, old)
		}
	}
	late := filepath.Join(drop, "z", ep(1))
	write(t, late, 2048)
	_ = os.Chtimes(late, old, old)
	if _, err := SaveWatchFolders(ctx, w.s, []string{drop}, domain.System); err != nil {
		t.Fatal(err)
	}
	im := &Importer{Store: w.s}
	for range 2 {
		start := time.Now()
		if err := im.WatchPass(ctx); err != nil {
			t.Fatal(err)
		}
		t.Log("pass took", time.Since(start))
	}
	if _, err := os.Stat(late); !os.IsNotExist(err) {
		t.Fatal("the new file after the cap was not imported")
	}
	// A left-alone file is looked at again once it changes.
	left := filepath.Join(drop, "a", "Unknown Thing 0001.mkv")
	before := watchSeen.m[left]
	older := old.Add(-time.Hour)
	_ = os.Chtimes(left, older, older)
	if err := im.WatchPass(ctx); err != nil {
		t.Fatal(err)
	}
	if before == "" || watchSeen.m[left] == before {
		t.Fatalf("a changed file was not looked at again (%q)", before)
	}
}
