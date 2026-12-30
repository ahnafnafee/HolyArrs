package plugins

import (
	"os"
	"strings"
)

// envGPU turns graphics card access for plugins on. It is off unless whoever
// runs HolyArrs sets it: the access widens the sandbox.
const envGPU = "HOLYARRS_PLUGIN_GPU"

// runsAsRoot is a variable so tests can play root. As root, a plugin with the
// card could write the kernel's settings under /proc, so it gets no card.
// Root in a user namespace that maps it to an ordinary host account (rootless
// Docker, where the guide says PUID=0) cannot, so it does not count.
var runsAsRoot = func() bool {
	r, e, s := os.Getuid(), os.Geteuid(), suid()
	if r != 0 && e != 0 && s != 0 {
		return false
	}
	return !rootIsMapped()
}

// gpuGrant says whether an approved plugin gets the card, and why not.
func gpuGrant() (bool, string) {
	switch {
	case !gpuOn():
		return false, "which is off: set " + envGPU + "=true"
	case runsAsRoot():
		return false, "which is off while HolyArrs runs as root: set PUID and PGID to a normal user"
	}
	return true, ""
}

func gpuOn() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(envGPU))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
