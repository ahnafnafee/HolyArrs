package importer

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The reason names a folder outside the roots only when it is there; a folder
// that is missing or may not be listed keeps its own line.
func TestUnseenWhyForAFolderNotRead(t *testing.T) {
	base := t.TempDir()
	root, done := filepath.Join(base, "downloads"), filepath.Join(base, "downloads2")
	locked := filepath.Join(done, "locked")
	for _, d := range []string{root, filepath.Join(root, "sub"), locked} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	im := &Importer{SavePath: root}
	sab := domain.Downloader{Name: "SABnzbd", Adapter: "sabnzbd", Protocol: "usenet"}
	paired := sab
	paired.PathMap = []domain.PathMap{{Theirs: "/data", Ours: filepath.Join(base, "pair") + string(filepath.Separator)}}
	torrent := domain.Downloader{Name: "q", Adapter: "qbittorrent", Protocol: "torrent"}
	why := func(dr domain.Downloader, dir string) string {
		return im.unseenWhy(dr, "/theirs", "", nil, dir, true, nil, true)
	}

	const lead = "HolyArrs doesn't read the folder this download is saved in: /theirs; add a path pair for it or for a folder above it in Settings › Downloaders, "
	if got := why(sab, done); got != lead+"or press Test there, then import again" || !CanImportAgain(got) || RetriesOnItsOwn(got) {
		t.Errorf("no path pair: %q", got)
	}
	// Test learns nothing once a pair exists, and never for a torrent client.
	for _, dr := range []domain.Downloader{paired, torrent} {
		if got := why(dr, done); got != lead+"then import again" {
			t.Errorf("%s: %q", dr.Name, got)
		}
	}
	for _, dir := range []string{root, root + string(filepath.Separator), filepath.Join(root, "sub")} {
		if got := why(sab, dir); got != "" {
			t.Errorf("read folder %s: %q", dir, got)
		}
	}
	if got := why(sab, filepath.Join(base, "gone")); got != notThereWhy {
		t.Errorf("missing folder: %q", got)
	}
	if got := why(sab, "relative"); strings.Contains(got, "doesn't read") {
		t.Errorf("relative folder: %q", got)
	}
	// With files listed the folder was read.
	seen := []domain.SeenFile{{Name: "a.mkv"}}
	if got := im.unseenWhy(sab, "/theirs", "", seen, done, true, nil, true); got != "" {
		t.Errorf("files listed: %q", got)
	}
	// Nothing set up at all keeps the line that says so.
	if got := (&Importer{}).unseenWhy(sab, "/theirs", "", nil, done, true, nil, true); got != "" {
		t.Errorf("nothing set up: %q", got)
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if _, err := os.ReadDir(locked); err == nil || !os.IsPermission(err) {
		t.Logf("permissions are not enforced here (%v)", fs.ErrPermission)
		return
	}
	if got := why(sab, locked); got != noReadWhy {
		t.Errorf("folder that may not be listed: %q", got)
	}
}

// The folder named is the one the jobs share, not the job's own.
func TestJobsFolder(t *testing.T) {
	const rel = "Lab Band - First Light (2020) [FLAC]"
	for theirs, want := range map[string]string{
		"/data/completed/Music": "/data/completed/Music",
		"/data/completed/Music/Lab Band - First Light (2020) [FLAC]":   "/data/completed/Music",
		"/data/completed/Music/Lab.Band-First.Light.2020.FLAC.1/":      "/data/completed/Music",
		"/data/completed/Music/Lab Band - First Light (2020) [FLAC]_2": "/data/completed/Music",
		`D:\done\Music\Lab Band - First Light (2020) [FLAC].#12`:       `D:\done\Music`,
		"/data/completed/Music/Lab Band - Second Light (2021) [FLAC]":  "/data/completed/Music/Lab Band - Second Light (2021) [FLAC]",
		"/Lab Band - First Light (2020) [FLAC]":                        "/Lab Band - First Light (2020) [FLAC]",
		`D:\Lab Band - First Light (2020) [FLAC]`:                      `D:\`,
	} {
		if got := JobsFolder(theirs, rel); got != want {
			t.Errorf("%s: %s, want %s", theirs, got, want)
		}
	}
	if got := JobsFolder("/data/x", ""); got != "/data/x" {
		t.Errorf("no release: %s", got)
	}
}
