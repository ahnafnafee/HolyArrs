//go:build unix && !linux

package files

import "golang.org/x/sys/unix"

func blockUnit(st *unix.Statfs_t) uint64 { return uint64(st.Bsize) }
