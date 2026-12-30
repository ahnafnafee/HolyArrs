//go:build linux

package plugins

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

// Which missing folders count as back. An approval saved before shares were
// noted has only the numbers, which another share can have too, so on a share
// the owner selects Save once.
func TestFoldersBack(t *testing.T) {
	set := fakeMounts(t)
	media := t.TempDir()
	dir := filepath.Join(media, "movies")
	os.Mkdir(dir, 0o700)
	e := savedEngine(t)
	back := func(mount string) bool {
		t.Helper()
		p, err := e.installed("reader")
		if err != nil {
			t.Fatal(err)
		}
		g := p.Approval.Grants["movies"]
		g.Mount = mount
		p.Approval.Grants["movies"] = g
		return e.foldersBack(p)
	}
	set(media, "nfs4", "nas:/media rw", "/")
	saveFolder(t, e, dir)

	const nas = "nfs4 nas:/media /"
	for _, tc := range []struct {
		name, fstype, source, noted string
		want                        bool
	}{
		{"noted share", "nfs4", "nas:/media rw", nas, true},
		{"another share", "nfs4", "nas:/private rw", nas, false},
		{"share not noted", "nfs4", "nas:/media rw", "", false},
		{"SMB share not noted", "cifs", "//nas/media rw,serverino", "", false},
		{"SMB share with made-up inodes", "cifs", "//nas/media rw", "", false},
		{"SMB share where a user share was noted", "cifs", "//nas/media rw,serverino", "fuse.shfs shfs /media", false},
		{"local disk", "ext4", "/dev/sda1 rw", "", true},
	} {
		set(media, tc.fstype, tc.source, "/")
		if got := back(tc.noted); got != tc.want {
			t.Errorf("%s: back = %v, want %v", tc.name, got, tc.want)
		}
	}

	// A look runs every minute, so it writes nothing to the log.
	set(media, "nfs4", "nas:/media rw", "/")
	var out bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	p, _ := e.installed("reader")
	g := p.Approval.Grants["movies"]
	g.Dev++
	p.Approval.Grants["movies"] = g
	ok := e.foldersBack(p)
	slog.SetDefault(old)
	if !ok || out.Len() > 0 {
		t.Errorf("share with a new device number: back = %v, logged %q", ok, out.String())
	}

	set(media, "ext4", "/dev/sda1 rw", "/")
	os.Rename(dir, dir+".away")
	if back("") {
		t.Error("a missing folder is not back")
	}
	os.Rename(dir+".away", dir)
	p, _ = e.installed("reader")
	p.Approval.Folders = nil // the installed version asks for more than was approved
	if e.foldersBack(p) {
		t.Error("a plugin waiting for approval counts as ready")
	}
	os.Remove(filepath.Join(e.Dir, manifestDir, "reader.json"))
	if p, _ = e.installed("reader"); e.foldersBack(p) {
		t.Error("ready without knowing which folders it asks for")
	}
}
