package importer

import (
	"path/filepath"
	"runtime"
	"strings"
)

// UnsafeFolder reports whether p, with symlinks followed, is a filesystem
// or drive root, or overlaps the data folder dataDir (either holds the
// other). Such a folder must not be a Library or import folder: HolyArrs
// would move, rename or read its own database and keys. dataDir may be
// empty (only the root check runs then).
func UnsafeFolder(p, dataDir string) bool {
	p = realPath(p)
	if filepath.Dir(p) == p {
		return true
	}
	if dataDir == "" {
		return false
	}
	return pathsOverlap(p, realPath(dataDir))
}

// realPath follows links in p even when the end of p does not exist yet:
// the nearest folder that exists is resolved and the rest is put back, so
// /var/x/new and /private/var/x/new (macOS) compare equal.
func realPath(p string) string {
	p = filepath.Clean(p)
	rest := ""
	for q := p; ; {
		if r, err := filepath.EvalSymlinks(q); err == nil {
			return filepath.Join(r, rest)
		}
		up := filepath.Dir(q)
		if up == q {
			return p
		}
		rest = filepath.Join(filepath.Base(q), rest)
		q = up
	}
}

func pathsOverlap(a, b string) bool {
	if runtime.GOOS == "windows" {
		a, b = strings.ToLower(a), strings.ToLower(b)
	}
	if a == b {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(a, strings.TrimSuffix(b, sep)+sep) || strings.HasPrefix(b, strings.TrimSuffix(a, sep)+sep)
}
