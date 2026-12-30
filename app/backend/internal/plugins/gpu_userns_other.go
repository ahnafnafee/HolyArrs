//go:build !linux

package plugins

func rootIsMapped() bool { return false }
