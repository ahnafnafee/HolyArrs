package files

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestLockDirIsExclusiveAndReleased(t *testing.T) {
	dir := t.TempDir()
	unlock, err := LockDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LockDir(dir); !errors.Is(err, ErrDirLocked) {
		t.Fatalf("second lock: %v, want ErrDirLocked", err)
	}
	unlock()
	unlock() // twice is harmless
	again, err := LockDir(dir)
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	again()
}

func TestLockDirGoesOnWhenLocksAreUnsupported(t *testing.T) {
	orig := lockFile
	t.Cleanup(func() { lockFile = orig })
	lockFile = func(*os.File) error { return fmt.Errorf("%w: ENOLCK", errLockUnsupported) }
	unlock, err := LockDir(t.TempDir())
	if err != nil {
		t.Fatalf("unsupported locks refused: %v", err)
	}
	unlock()
	lockFile = func(*os.File) error { return ErrDirLocked }
	if _, err := LockDir(t.TempDir()); !errors.Is(err, ErrDirLocked) {
		t.Fatalf("held lock: %v, want ErrDirLocked", err)
	}
}

// On an SMB share used by override, a folder that cannot be locked is
// refused: nothing else stops a second copy from writing.
func TestLockDirRefusesUnlockableCIFSOverride(t *testing.T) {
	oldLock, oldShare := lockFile, shareOf
	t.Cleanup(func() { lockFile, shareOf = oldLock, oldShare })
	lockFile = func(*os.File) error { return errLockUnsupported }
	shareOf = func(string) (bool, string, error) { return true, "smb2", nil }

	t.Setenv(EnvAllowCIFSFolder, "1")
	if _, err := LockDir(t.TempDir()); err == nil {
		t.Fatal("unlockable SMB folder with the override was used")
	}
	shareOf = func(string) (bool, string, error) { return false, "", nil }
	unlock, err := LockDir(t.TempDir())
	if err != nil {
		t.Fatalf("unlockable local folder should still start with a warning: %v", err)
	}
	unlock()
}

// The SMB refusal names the override and the one-copy rule, so a user on a
// share finds the way out from the start-up page.
func TestShareFixNamesCIFSOverride(t *testing.T) {
	for _, kind := range []string{"cifs", "smb2"} {
		fix := ShareFix(kind)
		if !strings.Contains(fix, EnvAllowCIFSFolder) || !strings.Contains(fix, "replicas 1") {
			t.Fatalf("%s fix: %q", kind, fix)
		}
	}
	if strings.Contains(ShareFix("nfs"), EnvAllowCIFSFolder) {
		t.Fatal("NFS must not offer the SMB override")
	}
}
