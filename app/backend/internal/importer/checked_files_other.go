//go:build !linux

package importer

import "io/fs"

func fileNumber(fs.FileInfo) uint64 { return 0 }

func changeTime(fs.FileInfo) int64 { return 0 }
