//go:build linux

package plugins

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// savedEngine is an engine with one installed plugin, switched off, that asks
// for the folder "movies".
func savedEngine(t *testing.T) *Engine {
	t.Helper()
	e := &Engine{Dir: filepath.Join(t.TempDir(), "plugins")}
	if err := e.init(); err != nil {
		t.Fatal(err)
	}
	st, err := e.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("a", 64)
	st.Plugins["reader"] = &Installed{ID: "reader", Version: "1.0.0", SHA256: sha, Dir: versionDir("1.0.0", sha)}
	if err := e.store.save(st); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"id": "reader", "name": "Reader", "version": "1.0.0", "author": "a", "min_app_version": "1.0.0", "sha256": sha,
		"access": map[string]any{"hosts": []string{}, "actions": []string{}, "folders": []any{map[string]any{"name": "movies", "mode": "read"}}}})
	os.MkdirAll(filepath.Join(e.Dir, manifestDir), 0o700)
	if err := os.WriteFile(filepath.Join(e.Dir, manifestDir, "reader.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return e
}

// saveFolder saves dir as the plugin's folder, as the owner does, and returns the grant.
func saveFolder(t *testing.T, e *Engine, dir string) FolderGrant {
	t.Helper()
	if err := e.Approve("reader", ApproveInput{Folders: map[string]string{"movies": dir}}); err != nil {
		t.Fatal(err)
	}
	p, err := e.installed("reader")
	if err != nil {
		t.Fatal(err)
	}
	return p.Approval.Grants["movies"]
}

// The share is noted when the owner saves, not only at the plugin's next
// start: the server may restart while the plugin is off.
func TestSaveNotesNFSShare(t *testing.T) {
	set := fakeMounts(t)
	media := t.TempDir()
	dir := filepath.Join(media, "movies")
	os.Mkdir(dir, 0o700)
	e := savedEngine(t)

	set(media, "nfs4", "nas:/export/media rw,addr=10.0.0.5", "/")
	g := saveFolder(t, e, dir)
	if g.Mount != "nfs4 nas:/export/media /" || g.Mode != FolderRead {
		t.Fatalf("mount = %q, mode = %q", g.Mount, g.Mode)
	}
	f, err := openFolder(g.Path, g.Dev+1, g.Ino, g.Mount)
	if err != nil {
		t.Fatalf("the server restarted before the first start: %v", err)
	}
	f.Close()

	// A user share is still noted only at a start, where the other plugins'
	// folders are looked at too.
	set(dir, "fuse.shfs", "shfs", "/movies")
	if g := saveFolder(t, e, dir); g.Mount != "" {
		t.Errorf("user share noted on save: %q", g.Mount)
	}
	set(media, "xfs", "/dev/sda1", "/")
	if g := saveFolder(t, e, dir); g.Mount != "" {
		t.Errorf("disk noted on save: %q", g.Mount)
	}
}

// A Docker NFS volume names only the path (":/media") and has the server in
// its options, so the server is taken from there.
func TestNFSVolumeNamesItsServer(t *testing.T) {
	set := fakeMounts(t)
	dir := t.TempDir()
	dev, ino, err := folderID(dir)
	if err != nil {
		t.Fatal(err)
	}
	const opts = "rw,vers=4.2,clientaddr=10.0.0.9,mountaddr=10.0.0.8,addr="
	set(dir, "nfs4", ":/media "+opts+"10.0.0.5", "/")
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	mount := mountOf(f, dir)
	f.Close()
	if mount != "nfs4 10.0.0.5:/media /" {
		t.Fatalf("mount = %q", mount)
	}
	if f, err = openFolder(dir, dev+1, ino, mount); err != nil {
		t.Fatalf("same volume, new device: %v", err)
	}
	f.Close()
	set(dir, "nfs4", ":/media "+opts+"10.0.0.6", "/")
	if f, err := openFolder(dir, dev+1, ino, mount); err == nil {
		f.Close()
		t.Error("the same path on another server was accepted")
	}
}

// Another share can get the device number the chosen one had, and the top
// folders of two shares often have the same inode, so matching numbers are not
// enough once the share is noted.
func TestOpenFolderOtherShareSameNumbers(t *testing.T) {
	set := fakeMounts(t)
	dir := t.TempDir()
	dev, ino, err := folderID(dir)
	if err != nil {
		t.Fatal(err)
	}
	set(dir, "nfs4", "nas:/private", "/")
	if f, err := openFolder(dir, dev, ino, "nfs4 nas:/media /"); err == nil {
		f.Close()
		t.Error("another share with the same device and inode was accepted")
	}
	// Saved before shares were noted: the numbers are all there is.
	f, err := openFolder(dir, dev, ino, "")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
}

// An SMB share gets a new device number at every mount too. Its inodes are the
// server's only with serverino; without it the client makes them up.
func TestOpenFolderSMBNewDevice(t *testing.T) {
	set := fakeMounts(t)
	media := t.TempDir()
	dir := filepath.Join(media, "movies")
	os.Mkdir(dir, 0o700)
	e := savedEngine(t)
	for _, fstype := range []string{"cifs", "smb3"} {
		set(media, fstype, "//nas/media rw,addr=10.0.0.5,serverino", "/")
		g := saveFolder(t, e, dir)
		f, err := openFolder(g.Path, g.Dev+1, g.Ino, g.Mount)
		if err != nil {
			t.Fatalf("%s, new device: %v", fstype, err)
		}
		f.Close()
		for what, src := range map[string]string{
			"another share":        "//nas/private rw,serverino",
			"inodes made up later": "//nas/media rw,noserverino",
		} {
			set(media, fstype, src, "/")
			if f, err := openFolder(g.Path, g.Dev, g.Ino, g.Mount); err == nil {
				f.Close()
				t.Errorf("%s: %s was accepted", fstype, what)
			}
		}
		set(media, fstype, "//nas/media rw,serverino", "/")
		if f, err := openFolder(g.Path, g.Dev, g.Ino+1, g.Mount); err == nil {
			f.Close()
			t.Errorf("%s: another folder on the share was accepted", fstype)
		}
	}
	set(media, "cifs", "//nas/media rw,noserverino", "/")
	if g := saveFolder(t, e, dir); g.Mount != "" {
		t.Errorf("noted a share with made-up inodes: %q", g.Mount)
	}
}
