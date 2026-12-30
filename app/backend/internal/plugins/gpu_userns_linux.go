//go:build linux

package plugins

import (
	"os"
	"strconv"
	"strings"
)

// rootIsMapped says whether user id 0 in this process is an ordinary account
// of the host: the container runs in a user namespace (rootless Docker or
// Podman) that maps 0 to a non-zero id. That root holds no power over the
// kernel's own settings, so it is not what the root check guards against.
func rootIsMapped() bool {
	b, err := os.ReadFile("/proc/self/uid_map")
	if err != nil {
		return false
	}
	return uidMapMapsRoot(string(b))
}

// uidMapMapsRoot reads uid_map lines of "inside outside count". It is true
// only when id 0 is mapped, and to something other than the host's id 0.
func uidMapMapsRoot(m string) bool {
	for _, line := range strings.Split(m, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		inside, e1 := strconv.ParseUint(f[0], 10, 64)
		outside, e2 := strconv.ParseUint(f[1], 10, 64)
		count, e3 := strconv.ParseUint(f[2], 10, 64)
		if e1 != nil || e2 != nil || e3 != nil || count == 0 || inside != 0 {
			continue
		}
		return outside != 0
	}
	return false
}
