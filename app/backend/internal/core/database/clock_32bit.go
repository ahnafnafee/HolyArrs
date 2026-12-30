//go:build linux && (arm || 386)

package database

import (
	"time"
	"unsafe"

	"modernc.org/libc"
	sqlite3 "modernc.org/sqlite/lib"
)

// julianUnixEpochMS is 1 January 1970 as SQLite counts time: milliseconds since
// the start of the Julian calendar.
const julianUnixEpochMS = 210866760000000

// SQLite reads the time through a C library whose 32-bit build asks for the
// 64-bit clock first and only tries the older one when the kernel says it does
// not have it (ENOSYS). Older Synology kernels use that number for a call of
// their own, which answers "invalid argument" instead, so SQLite's 'now' is
// NULL or a wrong time and nothing that is stamped with a time can be saved
// (#3086). Give SQLite Go's clock, which picks the right call.
func init() {
	tls := libc.NewTLS()
	defer tls.Close()
	now := *(*uintptr)(unsafe.Pointer(&struct {
		f func(*libc.TLS, uintptr, uintptr) int32
	}{sqliteNow}))
	for p := sqlite3.Xsqlite3_vfs_find(tls, 0); p != 0; {
		vfs := *(**sqlite3.Tsqlite3_vfs)(unsafe.Pointer(&p))
		if vfs.FiVersion >= 2 && vfs.FxCurrentTimeInt64 != 0 {
			vfs.FxCurrentTimeInt64 = now
		}
		p = vfs.FpNext
	}
}

// sqliteNow is SQLite's xCurrentTimeInt64.
func sqliteNow(_ *libc.TLS, _ uintptr, out uintptr) int32 {
	**(**int64)(unsafe.Pointer(&out)) = julianUnixEpochMS + time.Now().UnixMilli()
	return sqlite3.SQLITE_OK
}
