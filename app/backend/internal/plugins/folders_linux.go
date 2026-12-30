//go:build linux

package plugins

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// folderID is a folder's device and inode number.
func folderID(path string) (dev, ino uint64, err error) {
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		return 0, 0, err
	}
	return uint64(st.Dev), st.Ino, nil
}

// chosenFolder is the grant for the folder the owner just saved. It is opened,
// not only looked at, because an NFS client mounts a file system inside a share
// when it is opened; until then its numbers are not the ones a start sees. The
// share is noted here already, as the server may restart before the first start.
func chosenFolder(path string) (FolderGrant, error) {
	fd, err := unix.Open(path, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return FolderGrant{}, err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return FolderGrant{}, err
	}
	g := FolderGrant{Path: path, Dev: uint64(st.Dev), Ino: st.Ino}
	if mount := mountOf(f, path); onShare(mount) {
		g.Mount = mount
	}
	return g, nil
}

// openFolder opens an approved folder without following any link on the
// way (openat2 RESOLVE_NO_SYMLINKS; older kernels check the path resolves
// to itself) and checks it is still the same folder: the same device and
// inode, or the very same mount (see mountOf; Unraid's mover changes the
// inode of a user share's folder, a server restart its device). On NFS and SMB
// the share counts instead of the device, which another share may have next time.
func openFolder(path string, dev, ino uint64, mount string) (*os.File, error) {
	how := unix.OpenHow{Flags: unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_MAGICLINKS}
	fd, err := unix.Openat2(unix.AT_FDCWD, path, &how)
	if errors.Is(err, unix.ENOSYS) {
		real, rerr := filepath.EvalSymlinks(path)
		if rerr != nil {
			return nil, rerr
		}
		if real != path {
			return nil, fmt.Errorf("%s now leads to %s", path, real)
		}
		fd, err = unix.Open(path, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	}
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		unix.Close(fd)
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	sameDev, sameIno := uint64(st.Dev) == dev, st.Ino == ino
	sameMount := mount != "" && mountOf(f, path) == mount
	kept := sameDev && sameIno || sameMount
	if onShare(mount) {
		kept = sameIno && sameMount
	}
	if !kept {
		f.Close()
		return nil, fmt.Errorf("%s is another folder now", path)
	}
	return f, nil
}

// logKept notes at a start that the opened folder was kept for its mount.
func logKept(f *os.File, g FolderGrant) {
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err == nil && (uint64(st.Dev) != g.Dev || st.Ino != g.Ino) {
		slog.Info("plugins: folder has a new inode or device on the same mount, kept", "path", g.Path, "mount", g.Mount)
	}
}

// procRoot is /proc/self; tests point it at made-up mount tables.
var procRoot = "/proc/self"

// mountOf says what is mounted at path when the opened folder f is itself
// the root of a shfs or mergerfs mount there: the filesystem type, its source and the
// folder inside it that was mounted. Such a filesystem may give one folder a new inode at any time, while the mount
// table still pins which folder is at path, and a mount point cannot be
// renamed or replaced from inside the container. For a folder anywhere on an
// NFS or SMB share it names the share (see shareSource), which stands in for the device: that is only
// the number free on this host when the share was mounted. "" for anything
// else, where only the device and inode identify the folder.
func mountOf(f *os.File, path string) string {
	a, b := mountLine(f)
	if a == nil {
		return ""
	}
	root := a[3]
	if onShare(b[0]) {
		source := shareSource(b)
		if source == "" {
			return ""
		}
		return b[0] + " " + source + " " + root
	}
	// A whole filesystem (root "/") names no folder, and a deleted one
	// is gone: both stay with the inode.
	if unescapeMount(a[4]) != path || (b[0] != "fuse.shfs" && b[0] != "fuse.mergerfs") || root == "/" || strings.HasSuffix(root, "//deleted") {
		return ""
	}
	return b[0] + " " + b[1] + " " + root
}

// maybeOnShare reports whether the opened folder is on an NFS or SMB share, also
// one mountOf has no name for. True when the mount table doesn't say.
func maybeOnShare(f *os.File) bool {
	_, b := mountLine(f)
	return b == nil || onShare(b[0])
}

// mountLine is the line of the mount table for the opened folder f, as its
// fields before and after the dash; nil when there is none.
func mountLine(f *os.File) (a, b []string) {
	info, err := os.ReadFile(fmt.Sprintf("%s/fdinfo/%d", procRoot, f.Fd()))
	if err != nil {
		return nil, nil
	}
	_, id, ok := strings.Cut(string(info), "mnt_id:")
	if !ok {
		return nil, nil
	}
	id, _, _ = strings.Cut(strings.TrimSpace(id), "\n")
	table, err := os.ReadFile(procRoot + "/mountinfo")
	if err != nil {
		return nil, nil
	}
	// id parent major:minor root point options [optional...] - type source super
	for _, line := range strings.Split(string(table), "\n") {
		left, right, ok := strings.Cut(line, " - ")
		a, b := strings.Fields(left), strings.Fields(right)
		if ok && len(a) >= 5 && len(b) >= 2 && a[0] == id {
			return a, b
		}
	}
	return nil, nil
}

// shareSource is the server and path of a share, from the type, source and
// options in the mount table. A Docker NFS volume has only ":/path" as its
// source and the server in the option addr. "" for an SMB share without
// serverino, where the inodes are made up at every mount.
func shareSource(b []string) string {
	var opts []string
	if len(b) > 2 {
		opts = strings.Split(b[2], ",")
	}
	if !strings.HasPrefix(b[0], "nfs") && !slices.Contains(opts, "serverino") {
		return ""
	}
	if strings.HasPrefix(b[1], ":") {
		for _, o := range opts {
			if addr, ok := strings.CutPrefix(o, "addr="); ok {
				return addr + b[1]
			}
		}
	}
	return b[1]
}

// othersWrite reports whether some plugin may write outside the folder at
// path. It could then reach the folder's parent by some other mount and
// rename another folder into its place, so a mount does not say which folder
// it is. Writing in the folder itself is fine, unless a mount lies below it.
func othersWrite(path string, writers []string) bool {
	for _, w := range writers {
		if w != path {
			return true
		}
		table, err := os.ReadFile(procRoot + "/mountinfo")
		if err != nil {
			return true
		}
		for _, line := range strings.Split(string(table), "\n") {
			if a := strings.Fields(line); len(a) > 4 && strings.HasPrefix(unescapeMount(a[4]), path+"/") {
				return true
			}
		}
	}
	return false
}

// unescapeMount undoes the octal escapes of a mountinfo field.
var unescapeMount = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace
