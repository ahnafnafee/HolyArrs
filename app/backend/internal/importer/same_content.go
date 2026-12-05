package importer

import (
	"bytes"
	"crypto/sha256"
	"io"
	"os"
)

// SameContent compares only the first and last MiB of two files of the
// given size. It is a quick check for a copy HolyArrs itself just wrote,
// and it cannot tell apart two different files that share their ends.
func SameContent(a, b string, size int64) bool { return sameContent(a, b, size) }

// SameFullContent reports whether two files hold the same bytes, reading
// both in full. Use it before removing the only other copy of a file.
func SameFullContent(a, b string) bool { return sameFullContent(a, b) }

func sameContent(a, b string, size int64) bool {
	sum := func(p string) []byte {
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil || fi.Size() != size {
			return nil
		}
		h := sha256.New()
		const mib = 1 << 20
		if _, err := io.CopyN(h, f, min(size, mib)); err != nil {
			return nil
		}
		if size > mib {
			if _, err := f.Seek(max(size-mib, mib), io.SeekStart); err != nil {
				return nil
			}
			if _, err := io.Copy(h, f); err != nil {
				return nil
			}
		}
		return h.Sum(nil)
	}
	x, y := sum(a), sum(b)
	return x != nil && bytes.Equal(x, y)
}

// sameFullContent hashes both files in full and compares them. Two names
// of one file, or a name that is not a plain file, are never "the same
// bytes": a caller that removes one would remove the only copy.
func sameFullContent(a, b string) bool {
	// Neither name may be a link or a pipe: they are checked before they
	// are opened, since opening a pipe can block and a link leads elsewhere.
	for _, p := range []string{a, b} {
		if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
			return false
		}
	}
	fa, err := os.Open(a)
	if err != nil {
		return false
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false
	}
	defer fb.Close()
	sa, err1 := fa.Stat()
	sb, err2 := fb.Stat()
	if err1 != nil || err2 != nil || !sa.Mode().IsRegular() || !sb.Mode().IsRegular() || sa.Size() != sb.Size() || os.SameFile(sa, sb) {
		return false
	}
	sum := func(f *os.File) []byte {
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return nil
		}
		return h.Sum(nil)
	}
	x, y := sum(fa), sum(fb)
	return x != nil && bytes.Equal(x, y)
}
