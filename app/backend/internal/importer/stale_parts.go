package importer

import (
	"os"
	"path/filepath"
	"strings"
)

func sweepStaleParts(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		n := e.Name()
		if !e.Type().IsRegular() || !strings.HasPrefix(n, ".holyarrs-") || !strings.HasSuffix(n, ".part") {
			continue
		}
		p := filepath.Join(dir, n)
		if _, live := activeParts.Load(p); live {
			continue
		}
		_ = os.Remove(p)
	}
}
