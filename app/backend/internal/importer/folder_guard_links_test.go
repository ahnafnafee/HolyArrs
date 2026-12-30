package importer

import (
	"os"
	"path/filepath"
	"testing"
)

// linkedDir makes a real folder and a link to it, and returns the real
// folder (links followed) and the link. It skips where links can't be made
// (Windows without the right).
func linkedDir(t *testing.T) (real, link string) {
	t.Helper()
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link = filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("links not available here:", err)
	}
	return real, link
}

// #2427: on macOS the temp folder sits under the /var link, so a folder that
// does not exist yet was compared as typed against folders with links
// followed.
func TestRealPathFollowsLinksForMissingTail(t *testing.T) {
	real, link := linkedDir(t)
	for _, c := range []struct{ in, want string }{
		{link, real},
		{filepath.Join(link, "new"), filepath.Join(real, "new")},
		{filepath.Join(link, "new", "deeper"), filepath.Join(real, "new", "deeper")},
		{filepath.Join(link, "new", "..", "other"), filepath.Join(real, "other")},
	} {
		if got := realPath(c.in); got != c.want {
			t.Errorf("realPath(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// Nothing on the path exists past the root: the path comes back cleaned.
	gone := filepath.Join(filepath.VolumeName(real)+string(filepath.Separator), "holyarrs-2427-none", "a")
	if got := realPath(gone + string(filepath.Separator)); got != gone {
		t.Errorf("realPath(missing) = %q, want %q", got, gone)
	}
}

// A new folder reached through a link into the data folder must be refused,
// even before it exists.
func TestUnsafeFolderSeesDataDirThroughLink(t *testing.T) {
	real, link := linkedDir(t)
	data := filepath.Join(real, "data")
	if err := os.Mkdir(data, 0o755); err != nil {
		t.Fatal(err)
	}
	if !UnsafeFolder(filepath.Join(link, "data", "movies-new"), data) {
		t.Error("a not-yet-made folder inside the data folder, through a link, was allowed")
	}
	if !UnsafeFolder(filepath.Join(real, "data", "movies-new"), filepath.Join(link, "data")) {
		t.Error("data folder given through a link: a folder inside it was allowed")
	}
	if UnsafeFolder(filepath.Join(link, "movies-new"), data) {
		t.Error("a sibling of the data folder was refused")
	}
}

func TestInsideFoldersFollowsLinksForMissingTail(t *testing.T) {
	real, link := linkedDir(t)
	if !insideFolders(filepath.Join(link, "new", "file.mkv"), []string{real}) {
		t.Error("a new file under the granted folder, through a link, was refused")
	}
	if !insideFolders(filepath.Join(real, "new", "file.mkv"), []string{link}) {
		t.Error("a new file under the granted folder given as a link was refused")
	}
	if insideFolders(filepath.Join(link, "..", "escape.mkv"), []string{real}) {
		t.Error("a path outside the granted folder was allowed")
	}
}
