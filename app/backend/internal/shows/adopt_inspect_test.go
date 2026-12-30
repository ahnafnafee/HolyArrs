package shows

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// Header facts are read before the write; inside it adopting only
// uses what was read and never opens a file, so a slow disk can't hold the
// write past its time cap.
func TestAdoptFileInfoReadsOnlyWhenAsked(t *testing.T) {
	root := t.TempDir()
	af := library.AdoptEpisodeFile{Path: "Show/Season 1/Show.S01E01.1080p.WEB.mkv", Keys: [][2]int{{1, 1}}}
	writeFile(t, filepath.Join(root, filepath.FromSlash(af.Path)), "x")
	got := inspectAdoptFiles(root, []library.AdoptEpisodeFile{af, {Path: "Show/extra.mkv"}}, "")
	if len(got) != 1 || got[af.Path]["inspection_size"] == nil {
		t.Fatalf("inspected %v", got)
	}
	if info := adoptFileInfo(root, af, false, ""); len(info) != 1 || info["step"] == nil {
		t.Fatalf("no-read info %v", info)
	}
}

// Files read at once each keep their own facts, and none is left out.
func TestInspectAdoptFilesReadsEveryFile(t *testing.T) {
	root := t.TempDir()
	var files []library.AdoptEpisodeFile
	for i := 1; i <= 3*inspectAtOnce; i++ {
		af := library.AdoptEpisodeFile{Path: fmt.Sprintf("Show/Season 1/Show.S01E%02d.mkv", i), Keys: [][2]int{{1, i}}}
		writeFile(t, filepath.Join(root, filepath.FromSlash(af.Path)), strings.Repeat("x", i))
		files = append(files, af, library.AdoptEpisodeFile{Path: fmt.Sprintf("Show/extra%d.mkv", i)})
	}
	got := inspectAdoptFiles(root, files, "")
	if len(got) != 3*inspectAtOnce {
		t.Fatalf("inspected %d files, want %d", len(got), 3*inspectAtOnce)
	}
	for i := 1; i <= 3*inspectAtOnce; i++ {
		if size := got[fmt.Sprintf("Show/Season 1/Show.S01E%02d.mkv", i)]["inspection_size"]; size != int64(i) {
			t.Fatalf("episode %d has size %v", i, size)
		}
	}
}
