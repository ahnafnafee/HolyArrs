//go:build linux

package plugins

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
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

// openFolder opens an approved folder without following any link on the
// way (openat2 RESOLVE_NO_SYMLINKS; older kernels check the path resolves
// to itself) and checks it is still the same folder: the same device and
// inode, or the very same mount (see mountOf; Unraid's mover changes the
// inode of a user share's folder, a server restart its device).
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
	if uint64(st.Dev) == dev && st.Ino == ino {
		return f, nil
	}
	if mount == "" || mountOf(f, path) != mount {
		f.Close()
		return nil, fmt.Errorf("%s is another folder now", path)
	}
	slog.Info("plugins: folder has a new inode or device on the same mount, kept", "path", path, "mount", mount)
	return f, nil
}

// procRoot is /proc/self; tests point it at made-up mount tables.
var procRoot = "/proc/self"

// mountOf says what is mounted at path when the opened folder f is itself
// the root of a shfs or mergerfs mount there: the filesystem type, its source and the
// folder inside it that was mounted. Such a filesystem may give one folder a new inode at any time, while the mount
// table still pins which folder is at path, and a mount point cannot be
// renamed or replaced from inside the container. "" for anything else,
// where only the inode identifies the folder.
func mountOf(f *os.File, path string) string {
	info, err := os.ReadFile(fmt.Sprintf("%s/fdinfo/%d", procRoot, f.Fd()))
	if err != nil {
		return ""
	}
	_, id, ok := strings.Cut(string(info), "mnt_id:")
	if !ok {
		return ""
	}
	id, _, _ = strings.Cut(strings.TrimSpace(id), "\n")
	table, err := os.ReadFile(procRoot + "/mountinfo")
	if err != nil {
		return ""
	}
	// id parent major:minor root point options [optional...] - type source super
	for _, line := range strings.Split(string(table), "\n") {
		left, right, ok := strings.Cut(line, " - ")
		a, b := strings.Fields(left), strings.Fields(right)
		if !ok || len(a) < 5 || len(b) < 2 || a[0] != id {
			continue
		}
		root := a[3]
		// A whole filesystem (root "/") names no folder, and a deleted one
		// is gone: both stay with the inode.
		if unescapeMount(a[4]) != path || (b[0] != "fuse.shfs" && b[0] != "fuse.mergerfs") || root == "/" || strings.HasSuffix(root, "//deleted") {
			return ""
		}
		return b[0] + " " + b[1] + " " + root
	}
	return ""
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
