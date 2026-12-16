//go:build !linux

package plugins

import "os"

func suid() int { return os.Geteuid() }
