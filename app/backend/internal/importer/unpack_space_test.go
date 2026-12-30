package importer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnpackSpaceTracksPartialOutputAndCopies(t *testing.T) {
	const id int64 = 84731
	defer unpacking.Delete(id)
	defer copying.Delete(id)
	dir := t.TempDir()
	parts := filepath.Join(dir, "parts")
	unpacking.Store(id, unpackWork{parts, 120})
	if _, _, written := UnpackSpace(id); written != 0 {
		t.Fatal("missing folder counted as extracted")
	}
	if err := os.Mkdir(parts, 0700); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(parts, "part")
	if err := os.WriteFile(src, make([]byte, 40), 0600); err != nil {
		t.Fatal(err)
	}
	if _, total, written := UnpackSpace(id); total != 120 || written != 40 {
		t.Fatal(total, written)
	}
	ops := trackCopy(id, Ops{})
	for i, name := range []string{"a", "b"} {
		if err := ops.Copy(src, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
		if n := CopiedBytes(id); n != int64(i+1)*40 {
			t.Fatal(n)
		}
	}
}
