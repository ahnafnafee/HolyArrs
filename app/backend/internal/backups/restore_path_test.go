package backups

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The damage check reads the file it is given, also when a folder name holds
// a character that means something in a database address.
func TestIntegrityReadsTheFileItIsGiven(t *testing.T) {
	for _, name := range []string{"conf", "conf#1", "conf%231", "conf 100%"} {
		root := t.TempDir()
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		junk := filepath.Join(dir, "main.db")
		if err := os.WriteFile(junk, []byte(strings.Repeat("not a database ", 100)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := integrity(junk); err == nil {
			t.Errorf("%s: a damaged file passed", name)
		}
		if es, _ := os.ReadDir(root); len(es) != 1 {
			t.Errorf("%s: the check left %d entries beside the folder", name, len(es)-1)
		}
	}
}
