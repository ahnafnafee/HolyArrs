package files

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCopyData(t *testing.T) {
	want := bytes.Repeat([]byte("holyarrs"), 1<<18)
	kernel := func(e error) error {
		return &fs.PathError{Op: "write", Path: "dst", Err: os.NewSyscallError("copy_file_range", e)}
	}
	plain := &fs.PathError{Op: "write", Path: "dst", Err: syscall.ENOSPC}
	for name, c := range map[string]struct {
		before int
		limit  int64 // 0: no limit
		err    error
		fails  bool
	}{
		"the kernel copy works":               {before: len(want)},
		"refused before the first byte":       {err: kernel(syscall.EACCES)},
		"refused part way":                    {before: 100_000, err: kernel(syscall.EACCES)},
		"another kernel refusal":              {before: 10, err: kernel(syscall.EBADF)},
		"refused part way under a size limit": {before: 4096, limit: int64(len(want)) - 5, err: kernel(syscall.EACCES)},
		"a plain write failure still fails":   {before: 10, err: plain, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			from := filepath.Join(dir, "from")
			if err := os.WriteFile(from, want, 0o600); err != nil {
				t.Fatal(err)
			}
			f, err := os.Open(from)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			var src io.Reader = f
			wantN := int64(len(want))
			if c.limit > 0 {
				src, wantN = io.LimitReader(f, c.limit), c.limit
			}
			dst, err := os.Create(filepath.Join(dir, "to"))
			if err != nil {
				t.Fatal(err)
			}
			defer dst.Close()
			old := systemCopy
			defer func() { systemCopy = old }()
			systemCopy = func(dst *os.File, src io.Reader) (int64, error) {
				n, err := io.CopyN(struct{ io.Writer }{dst}, src, int64(c.before))
				if err != nil {
					t.Fatal(err)
				}
				return n, c.err
			}
			n, err := CopyData(dst, src)
			if c.fails {
				if !errors.Is(err, syscall.ENOSPC) {
					t.Fatalf("err = %v, want the write failure", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(dst.Name())
			if err != nil {
				t.Fatal(err)
			}
			if n != wantN || !bytes.Equal(got, want[:wantN]) {
				t.Fatalf("copied %d (reported %d), want %d", len(got), n, wantN)
			}
		})
	}
}
