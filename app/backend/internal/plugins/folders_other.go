//go:build !linux

package plugins

import (
	"errors"
	"os"
)

func mountOf(*os.File, string) string { return "" }

func logKept(*os.File, FolderGrant) {}

func maybeOnShare(*os.File) bool { return true }

func othersWrite(string, []string) bool { return true }

// folderID is not needed off Linux, where plugins never run.
func folderID(string) (uint64, uint64, error) { return 0, 0, nil }

func chosenFolder(path string) (FolderGrant, error) { return FolderGrant{Path: path}, nil }

func openFolder(string, uint64, uint64, string) (*os.File, error) {
	return nil, errors.New("plugins run only on Linux")
}
