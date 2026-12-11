package library

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Usage counts the pictures the cache holds that it may drop, and their bytes.
// A plugin's picture (it can't be fetched again) is not counted.
func (c *ArtworkCache) Usage() (files int, bytes int64) {
	es, err := os.ReadDir(c.Dir)
	if err != nil {
		return 0, 0
	}
	for _, e := range es {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") || c.isKept(e.Name()) {
			continue
		}
		if in, err := e.Info(); err == nil {
			files++
			bytes += in.Size()
		}
	}
	return files, bytes
}

// Clear drops every picture last shown since the given time (zero: every
// picture) and returns how many went and their bytes. Pictures come back
// from their source the next time a page asks. A plugin's picture stays.
func (c *ArtworkCache) Clear(since time.Time) (files int, bytes int64) {
	c.trimMu.Lock()
	defer c.trimMu.Unlock()
	es, err := os.ReadDir(c.Dir)
	if err != nil {
		return 0, 0
	}
	for _, e := range es {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || c.isKept(name) {
			continue
		}
		in, err := e.Info()
		if err != nil || (!since.IsZero() && in.ModTime().Before(since)) {
			continue
		}
		if os.Remove(filepath.Join(c.Dir, name)) == nil {
			files++
			bytes += in.Size()
			_ = os.Remove(filepath.Join(c.Dir, checkName(name)))
			_ = os.Remove(filepath.Join(c.Dir, tmdbName(name)))
		}
	}
	c.mu.Lock()
	c.counted = false // count again at the next download
	c.mu.Unlock()
	return files, bytes
}

func (c *ArtworkCache) isKept(name string) bool {
	_, err := os.Stat(filepath.Join(c.Dir, keepName(name)))
	return err == nil
}
