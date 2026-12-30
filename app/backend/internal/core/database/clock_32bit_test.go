//go:build linux && (arm || 386)

package database

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// TestSQLiteHasTheTime covers #3086: SQLite must know the time on 32-bit Linux.
func TestSQLiteHasTheTime(t *testing.T) {
	db, err := sql.Open("sqlite", FileURI(filepath.Join(t.TempDir(), "clock.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var unix sql.NullInt64
	var stamp sql.NullString
	err = db.QueryRow(`SELECT CAST(strftime('%s','now') AS INTEGER), CURRENT_TIMESTAMP`).Scan(&unix, &stamp)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Now().Unix() - unix.Int64; !unix.Valid || d < -5 || d > 5 {
		t.Fatalf("strftime now = %v, want about %d", unix, time.Now().Unix())
	}
	if _, err := time.Parse("2006-01-02 15:04:05", stamp.String); err != nil {
		t.Fatalf("CURRENT_TIMESTAMP = %v: %v", stamp, err)
	}
}

// TestFirstStartOn32Bit runs every migration, the step that failed on the NAS.
func TestFirstStartOn32Bit(t *testing.T) {
	s, err := Open(t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
}

// TestOldSynologyClock runs the two tests above again in a process whose
// kernel answers the 64-bit clock call the way Synology's 3.2 does: that
// number is a call of its own there, so it says EINVAL and not ENOSYS.
func TestOldSynologyClock(t *testing.T) {
	const child = "HOLYARRS_TEST_OLD_CLOCK"
	if os.Getenv(child) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestOldSynologyClock$", "-test.v")
		cmd.Env = append(os.Environ(), child+"=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if strings.Contains(string(out), "--- SKIP") {
			if os.Getenv("CI") != "" {
				t.Fatalf("nothing was tested:\n%s", out)
			}
			t.Skipf("%s", out)
		}
		return
	}
	if err := refuseClock64(); err != nil {
		t.Skipf("no seccomp here: %v", err)
	}
	var ts [2]int64
	if _, _, e := unix.Syscall(unix.SYS_CLOCK_GETTIME64, unix.CLOCK_REALTIME, uintptr(unsafe.Pointer(&ts)), 0); e != unix.EINVAL {
		t.Fatalf("clock_gettime64 = %v, want EINVAL", e)
	}
	t.Run("time", TestSQLiteHasTheTime)
	t.Run("first start", TestFirstStartOn32Bit)
}

// refuseClock64 makes clock_gettime64 answer EINVAL in every thread of this process.
func refuseClock64() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return err
	}
	filter := []unix.SockFilter{
		{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS}, // the call's number
		{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, Jf: 1, K: unix.SYS_CLOCK_GETTIME64},
		{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ERRNO | uint32(unix.EINVAL)},
		{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ALLOW},
	}
	prog := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	r, _, e := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, unix.SECCOMP_FILTER_FLAG_TSYNC, uintptr(unsafe.Pointer(&prog)))
	runtime.KeepAlive(filter)
	if e != 0 {
		return e
	}
	if r != 0 {
		return fmt.Errorf("thread %d did not take the filter", r)
	}
	return nil
}
