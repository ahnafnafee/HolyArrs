package downloads

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/files"
)

// Shares and pools report free space like any drive (#2712): a grab there
// must be measured, not held. /dev/shm stands in for one, since it is on the
// list of places the database refuses. Point TMPDIR at a real share to test it.
func TestSpaceMeasuresNetworkShares(t *testing.T) {
	dirs := []string{t.TempDir()}
	if remote, _, err := files.IsNetworkShare("/dev/shm"); err == nil && remote {
		dirs = append(dirs, "/dev/shm")
	}
	for _, dir := range dirs {
		b := &spaceBudget{}
		v := b.disk(dir)
		if v == nil || v.left <= 0 {
			t.Fatalf("%s was not measured: %+v", dir, v)
		}
		sub, err := os.MkdirTemp(dir, "holyarrs-space")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(sub)
		if b.disk(sub) != v {
			t.Fatalf("two folders on %s were counted as two drives", dir)
		}
		if (&spaceBudget{}).disk(filepath.Join(sub, "missing")) != nil {
			t.Fatal("a missing folder must stay unknown")
		}
	}
}
