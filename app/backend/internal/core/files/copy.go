package files

import (
	"errors"
	"io"
	"os"
)

// systemCopy lets the system copy inside the kernel where it can. Tests swap it.
var systemCopy = func(dst *os.File, src io.Reader) (int64, error) {
	return io.Copy(dst, src)
}

// CopyData copies src to dst and returns the bytes written. On Linux Go
// first asks the kernel to copy (copy_file_range), and some network shares
// (NFS 4.2) refuse that with "permission denied" while reading and writing
// work. Like .NET's File.Copy that Sonarr and Radarr use, any refusal of the
// kernel copy goes on with a plain copy from where it stopped; a real read
// or write problem fails again there.
func CopyData(dst *os.File, src io.Reader) (int64, error) {
	n, err := systemCopy(dst, src)
	var se *os.SyscallError
	if !errors.As(err, &se) || se.Syscall != "copy_file_range" {
		return n, err
	}
	// The wrappers hide the files, so the plain copy never takes the kernel's way.
	m, err := io.CopyBuffer(struct{ io.Writer }{dst}, struct{ io.Reader }{src}, make([]byte, 1<<20))
	return n + m, err
}
