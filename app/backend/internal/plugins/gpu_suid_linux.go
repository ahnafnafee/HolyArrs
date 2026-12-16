//go:build linux

package plugins

import "golang.org/x/sys/unix"

// suid is the saved user id: a plugin keeps it across exec and could switch
// back to it.
func suid() int {
	_, _, s := unix.Getresuid()
	return s
}
