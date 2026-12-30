package importer

import (
	"math"
	"os"
	"sync"
)

// The importer knows the actual size only after reading the archive headers.
// Share the temporary directory only for the lifetime of this import.
var unpacking sync.Map

type unpackWork struct {
	dir   string
	total int64
}

func UnpackSpace(id int64) (dir string, total, written int64) {
	if work, ok := unpacking.Load(id); ok {
		u := work.(unpackWork)
		written = dirSize(u.dir)
		// A missing or unreadable directory must not count as fully extracted.
		if written == math.MaxInt64 {
			written = 0
		}
		return u.dir, u.total, written
	}
	return "", 0, 0
}

// A copy is written into a temporary file before it gets its final name.
// Count earlier files of the same pack as well as the current part.
var copying sync.Map

type copyWork struct {
	part string
	done int64
}

func trackCopy(id int64, ops Ops) Ops {
	if ops.Copy != nil {
		return ops
	}
	var done int64
	ops.Copy = func(src, dst string) error {
		err := copyWithProgress(src, dst, func(part string) { copying.Store(id, copyWork{part, done}) })
		if err == nil {
			if info, e := os.Stat(dst); e == nil {
				done += info.Size()
			}
		}
		copying.Store(id, copyWork{done: done})
		return err
	}
	return ops
}

func CopiedBytes(id int64) int64 {
	v, ok := copying.Load(id)
	if !ok {
		return 0
	}
	c := v.(copyWork)
	if c.part != "" {
		if info, err := os.Stat(c.part); err == nil {
			return c.done + info.Size()
		}
	}
	return c.done
}
