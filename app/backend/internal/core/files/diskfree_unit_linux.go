package files

import "golang.org/x/sys/unix"

// blockUnit is the size block counts are in. Bsize is only the best read
// size, and on sshfs it can be hundreds of times larger.
func blockUnit(st *unix.Statfs_t) uint64 { return uint64(st.Frsize) }
