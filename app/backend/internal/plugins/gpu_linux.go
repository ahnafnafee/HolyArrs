//go:build linux

package plugins

import (
	"path/filepath"

	"golang.org/x/sys/unix"
)

// gpuPaths is what a plugin allowed to use the graphics card gets on top of
// the sandbox's usual paths.
type gpuPaths struct {
	// Devices are opened for reading, writing and device calls.
	Devices []string `json:"devices"`
	// Libs hold the drivers a container toolkit mounts from the host.
	Libs []string `json:"libs"`
	// Info is what drivers read to find the card.
	Info []string `json:"info"`
	// Proc is the process folder. A driver names its threads by writing
	// there, in the encoder the plugin starts, so the rule cannot be for one
	// process. Files may be written, none made or removed.
	Proc []string `json:"proc"`
}

// hostGPU lists this machine's graphics paths. A path that is not there is
// left out by the rule itself, so one list serves every vendor.
func hostGPU() *gpuPaths {
	nvidia, _ := filepath.Glob("/dev/nvidia*")
	return &gpuPaths{
		// /dev/dxg and /usr/lib/wsl are the card under Docker Desktop on Windows (WSL).
		Devices: append(nvidia, "/dev/dri", "/dev/dxg"),
		Libs:    []string{"/lib", "/lib64", "/usr/lib", "/usr/lib64", "/usr/lib/wsl"},
		Info:    []string{"/etc/ld.so.cache", "/sys/bus/pci", "/sys/class/drm", "/sys/dev/char", "/sys/devices", "/sys/module"},
		Proc:    []string{"/proc"},
	}
}

// allow adds the Landlock rules through add, the ruleset's own helper.
func (g *gpuPaths) allow(add func(path string, dirAccess, fileAccess uint64, required bool) error) error {
	// Opening a file with O_TRUNC, as a plain write does, needs both.
	const llFileWrite = unix.LANDLOCK_ACCESS_FS_WRITE_FILE | unix.LANDLOCK_ACCESS_FS_TRUNCATE
	const device = llFileRW | unix.LANDLOCK_ACCESS_FS_IOCTL_DEV
	for _, set := range []struct {
		paths     []string
		dir, file uint64
	}{
		{g.Devices, device | unix.LANDLOCK_ACCESS_FS_READ_DIR, device},
		{g.Libs, llDirRead | unix.LANDLOCK_ACCESS_FS_EXECUTE, llFileRead | unix.LANDLOCK_ACCESS_FS_EXECUTE},
		{g.Info, llDirRead, llFileRead},
		{g.Proc, llDirRead | llFileWrite, llFileRead | llFileWrite},
	} {
		for _, p := range set.paths {
			if err := add(p, set.dir, set.file, false); err != nil {
				return err
			}
		}
	}
	return nil
}
