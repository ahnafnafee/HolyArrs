package downloads

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Lookalike torrents in HolyArrs' own category must stay put: a remote file
// of the same size with no shared title word, a same-title file of another
// size, and a same-name same-size local copy on another inode.
func TestMoveReplacedLeavesLookalikes(t *testing.T) {
	w, m, id, _ := replacedDownload(t, "Other/Unrelated.mkv")
	dlDir := t.TempDir()
	libDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(libDir, "Heat (1995)"), 0o700); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(libDir, "Heat (1995)", "Heat (1995).mkv")
	if err := os.WriteFile(lib, make([]byte, 30<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(dlDir, "Heat.1995.1080p.mkv")
	if err := os.WriteFile(copyPath, make([]byte, 30<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := statKeep(lib)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(lib)

	hOtherTitle := strings.Repeat("1", 40)
	hOtherSize := strings.Repeat("2", 40)
	hCopy := strings.Repeat("3", 40)
	me := newMultiMoveEngine(
		Job{ID: hOtherTitle, Name: "Casino.1995.1080p.mkv", Category: "holyarrs", ContentPath: "/remote/Casino.1995.1080p.mkv", Size: 30 << 20},
		Job{ID: hOtherSize, Name: "Heat.1995.2160p.mkv", Category: "holyarrs", ContentPath: "/remote/Heat.1995.2160p.mkv", Size: 31 << 20,
			Files: []File{{Name: "Heat.1995.2160p.mkv", Size: 31 << 20}}},
		Job{ID: hCopy, Name: "Heat.1995.1080p.mkv", Category: "holyarrs", ContentPath: copyPath, Size: 30 << 20},
	)
	m.Engine = func(domain.Downloader) (Engine, error) { return me, nil }
	m.Forget(w.download(t, id).DownloaderID)

	m.MoveReplacedFiles(context.Background(), []ReplacedFile{{Root: libDir, Rel: "Heat (1995)/Heat (1995).mkv", Size: info.Size(), Info: info}})
	if len(me.moves) != 0 {
		t.Fatalf("lookalikes moved: %v", me.moves)
	}
}

// With the setting off, nothing is listed at all.
func TestMoveReplacedOffListsNothing(t *testing.T) {
	w, m, id, _ := replacedDownload(t, "Other/Unrelated.mkv")
	if err := execSQL(w, `UPDATE downloaders SET category_after_replace = ''`); err != nil {
		t.Fatal(err)
	}
	me := newMultiMoveEngine(Job{ID: strings.Repeat("4", 40), Name: "Heat", Category: "holyarrs", Size: 1})
	m.Engine = func(domain.Downloader) (Engine, error) { return me, nil }
	m.Forget(w.download(t, id).DownloaderID)
	m.MoveReplacedFiles(context.Background(), []ReplacedFile{{Root: replRoot, Rel: "Heat (1995)/Heat.mkv", Size: 1}})
	if me.listCalls != 0 || len(me.moves) != 0 {
		t.Fatalf("setting off but list=%d moves=%v", me.listCalls, me.moves)
	}
}
