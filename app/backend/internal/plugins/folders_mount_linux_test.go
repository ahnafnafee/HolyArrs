//go:build linux

package plugins

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeMounts gives every open file mount ID 7 and returns a setter for the
// mount table.
func fakeMounts(t *testing.T) func(point, fstype, source, root string) {
	t.Helper()
	proc := t.TempDir()
	os.Mkdir(filepath.Join(proc, "fdinfo"), 0o700)
	for fd := range 1024 {
		if err := os.WriteFile(fmt.Sprintf("%s/fdinfo/%d", proc, fd), []byte("pos:\t0\nmnt_id:\t7\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := procRoot
	procRoot = proc
	t.Cleanup(func() { procRoot = old })
	return func(point, fstype, source, root string) {
		line := fmt.Sprintf("1 0 0:1 / / rw - overlay overlay rw\n7 1 0:59 %s %s rw,nosuid shared:1 - %s %s rw\n", root, point, fstype, source)
		if err := os.WriteFile(proc+"/mountinfo", []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// Unraid's mover gives a user-share folder a new inode (#2165): the folder
// stays approved only while the very same mount is at its path.
func TestOpenFolderNewInodeSameMount(t *testing.T) {
	set := fakeMounts(t)
	dir := filepath.Join(t.TempDir(), "my downloads")
	os.Mkdir(dir, 0o700)
	dev, ino, err := folderID(dir)
	if err != nil {
		t.Fatal(err)
	}
	point := filepath.Dir(dir) + `/my\040downloads`
	const root = "/downloads/slskd/complete"
	set(point, "fuse.shfs", "shfs", root)
	f, err := openFolder(dir, dev, ino, "")
	if err != nil {
		t.Fatal(err)
	}
	mount := mountOf(f, dir)
	f.Close()
	if mount != "fuse.shfs shfs "+root {
		t.Fatalf("mount = %q", mount)
	}
	moved := ino + 1
	if f, err = openFolder(dir, dev, moved, mount); err != nil {
		t.Fatalf("same mount, new inode: %v", err)
	}
	f.Close()

	refused := func(what string, d, i uint64, m string) {
		t.Helper()
		if f, err := openFolder(dir, d, i, m); err == nil {
			f.Close()
			t.Errorf("%s was accepted", what)
		}
	}
	refused("a grant without a mount", dev, moved, "")
	refused("another device without a mount", dev+1, ino, "")
	if f, err = openFolder(dir, dev+1, ino, mount); err != nil {
		t.Fatalf("same mount, new device after a restart: %v", err)
	}
	f.Close()
	for what, m := range map[string][4]string{
		"another host folder":         {point, "fuse.shfs", "shfs", "/private"},
		"a sibling host folder":       {point, "fuse.shfs", "shfs", root + "2"},
		"another source":              {point, "fuse.shfs", "other", root},
		"another filesystem":          {point, "fuse.mergerfs", "shfs", root},
		"a removed folder":            {point, "fuse.shfs", "shfs", root + "//deleted"},
		"a folder inside the mount":   {filepath.Dir(dir), "fuse.shfs", "shfs", root},
		"a disk filesystem":           {point, "xfs", "/dev/md1", root},
		"another FUSE filesystem":     {point, "fuse.rclone", "shfs", root},
		"nothing mounted at the path": {"/elsewhere", "fuse.shfs", "shfs", root},
	} {
		set(m[0], m[1], m[2], m[3])
		refused(what, dev, moved, mount)
	}
	// Even a matching mount table never lets a link through.
	set(point, "fuse.shfs", "shfs", root)
	os.Rename(dir, dir+".old")
	os.Symlink(dir+".old", dir)
	refused("a link", dev, ino, mount)
}

// An NFS share gets whatever device number is free when it is mounted, so a
// restart or another host changes it. The folder stays approved only while its
// inode and the share are the same.
func TestOpenFolderNFSNewDevice(t *testing.T) {
	set := fakeMounts(t)
	media := t.TempDir()
	dir := filepath.Join(media, "movies")
	os.Mkdir(dir, 0o700)
	dev, ino, err := folderID(dir)
	if err != nil {
		t.Fatal(err)
	}
	open := func(d, i uint64, mount string) error {
		f, err := openFolder(dir, d, i, mount)
		if err == nil {
			f.Close()
		}
		return err
	}
	for what, m := range map[string][3]string{
		"a folder below the mount":      {media, "nfs4", "nas:/export/media"},
		"an NFSv3 share":                {media, "nfs", "nas:/export/media"},
		"a bind mount of the folder":    {dir, "nfs4", "nas:/export/media/movies"}, // the kernel puts the subfolder in the source, the root stays /
		"a share name with odd letters": {media, "nfs4", `nas:/my\040media`},
	} {
		set(m[0], m[1], m[2], "/")
		f, err := os.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		mount := mountOf(f, dir)
		f.Close()
		if mount != m[1]+" "+m[2]+" /" {
			t.Errorf("%s: mount = %q", what, mount)
		}
		if err := open(dev+1, ino, mount); err != nil {
			t.Errorf("%s, new device: %v", what, err)
		}
		if open(dev, ino+1, mount) == nil || open(dev+1, ino+1, mount) == nil {
			t.Errorf("%s: another folder on the same share was accepted", what)
		}
		if open(dev+1, ino, "") == nil {
			t.Errorf("%s: an approval that never noted the share was accepted", what)
		}
	}

	const mount = "nfs4 nas:/export/media /"
	for what, m := range map[string][3]string{
		"another share with the same inode":    {media, "nfs4", "nas:/export/private"},
		"another server with the same inode":   {media, "nfs4", "nas2:/export/media"},
		"a bind mount of another folder":       {dir, "nfs4", "nas:/export/media/private"},
		"a disk with the same inode":           {media, "xfs", "nas:/export/media"},
		"a FUSE filesystem that calls it NFS":  {media, "fuse.nfs4", "nas:/export/media"},
		"a user share mounted at the folder":   {dir, "fuse.shfs", "nas:/export/media"},
		"the same share over another protocol": {media, "nfs", "nas:/export/media"},
	} {
		set(m[0], m[1], m[2], "/")
		if open(dev+1, ino, mount) == nil {
			t.Errorf("%s was accepted", what)
		}
	}

	set(media, "nfs4", "nas:/export/media", "/")
	os.Rename(dir, dir+".old")
	os.Mkdir(dir, 0o700)
	if open(dev+1, ino, mount) == nil {
		t.Error("a folder swapped into the same place was accepted")
	}
	os.Remove(dir)
	os.Symlink(dir+".old", dir)
	if open(dev+1, ino, mount) == nil {
		t.Error("a link to the chosen folder was followed")
	}
}

func TestOthersWrite(t *testing.T) {
	set := fakeMounts(t)
	set("/downloads", "fuse.shfs", "shfs", "/data/downloads")
	for _, c := range []struct {
		writers []string
		want    bool
	}{
		{nil, false},
		{[]string{"/downloads"}, false},
		{[]string{"/data"}, true},
		{[]string{"/downloads2"}, true},
		{[]string{"/downloads/inner"}, true}, // may be a mount of the parent
		{[]string{"/downloads", "/media"}, true},
	} {
		if got := othersWrite("/downloads", c.writers); got != c.want {
			t.Errorf("writers %v: %v, want %v", c.writers, got, c.want)
		}
	}
	set("/downloads/all", "fuse.shfs", "shfs", "/data")
	if !othersWrite("/downloads", []string{"/downloads"}) {
		t.Error("a mount below the written folder was missed")
	}
}

func TestMountOfWholeFilesystem(t *testing.T) {
	set := fakeMounts(t)
	dir := t.TempDir()
	set(dir, "fuse.mergerfs", "pool", "/")
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if m := mountOf(f, dir); m != "" {
		t.Errorf("a whole filesystem names no folder, got %q", m)
	}
}

// The mount is noted only for the chosen folder, and dropped for good once a
// plugin may write elsewhere.
func TestRecordAndForgetMounts(t *testing.T) {
	set := fakeMounts(t)
	dir := t.TempDir()
	set(dir, "fuse.shfs", "shfs", "/downloads")
	dev, ino, err := folderID(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{store: &Store{dir: t.TempDir()}}
	sha := strings.Repeat("a", 64)
	save := func(grants map[string]FolderGrant) {
		t.Helper()
		st, err := e.store.Load()
		if err != nil {
			t.Fatal(err)
		}
		clear(st.Plugins)
		for id, g := range grants {
			st.Plugins[id] = &Installed{ID: id, Version: "1.0.0", SHA256: sha, Dir: versionDir("1.0.0", sha),
				Approval: &Approval{Grants: map[string]FolderGrant{"f": g}}}
		}
		if err := e.store.save(st); err != nil {
			t.Fatal(err)
		}
	}
	mount := func(id string) string {
		t.Helper()
		st, err := e.store.Load()
		if err != nil {
			t.Fatal(err)
		}
		return st.Plugins[id].Approval.Grants["f"].Mount
	}
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	opened := []GrantedFolder{{Name: "f", Path: dir, File: f}}
	const want = "fuse.shfs shfs /downloads"
	chosen := FolderGrant{Path: dir, Mode: FolderRead, Dev: dev, Ino: ino}
	other := chosen
	other.Ino++
	writer := FolderGrant{Path: "/data", Mode: FolderReadWrite}

	save(map[string]FolderGrant{"reader": chosen, "stranger": chosen})
	if err := e.recordMounts("reader", opened); err != nil {
		t.Fatal(err)
	}
	if mount("reader") != want || mount("stranger") != "" {
		t.Errorf("noted %q and %q", mount("reader"), mount("stranger"))
	}
	if err := e.forgetMounts(); err != nil || mount("reader") != want {
		t.Errorf("dropped with no writer: %v", err)
	}
	save(map[string]FolderGrant{"reader": other})
	if err := e.recordMounts("reader", opened); err != nil || mount("reader") != "" {
		t.Errorf("noted for a folder that is not the chosen one: %v", err)
	}
	save(map[string]FolderGrant{"reader": chosen, "writer": writer})
	if err := e.recordMounts("reader", opened); err != nil || mount("reader") != "" {
		t.Errorf("noted while a plugin writes elsewhere: %v", err)
	}
	chosen.Mount = want
	save(map[string]FolderGrant{"reader": chosen, "writer": writer})
	if err := e.forgetMounts(); err != nil || mount("reader") != "" {
		t.Errorf("kept while a plugin writes elsewhere: %v", err)
	}

	// On NFS the inode is still checked, so a plugin that writes elsewhere
	// can't pass another folder off as this one: the share is noted and kept.
	set(filepath.Dir(dir), "nfs4", "nas:/export", "/")
	const share = "nfs4 nas:/export /"
	chosen.Mount = "" // as saved before shares were noted
	save(map[string]FolderGrant{"reader": chosen, "writer": writer})
	if err := e.recordMounts("reader", opened); err != nil || mount("reader") != share {
		t.Errorf("share noted as %q: %v", mount("reader"), err)
	}
	if err := e.forgetMounts(); err != nil || mount("reader") != share {
		t.Errorf("share dropped: %v", err)
	}
	remounted := chosen
	remounted.Dev++
	save(map[string]FolderGrant{"reader": remounted})
	if err := e.recordMounts("reader", opened); err != nil || mount("reader") != "" {
		t.Errorf("share noted for a folder whose device already changed: %v", err)
	}
}
