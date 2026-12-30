package mediaservers

import (
	"strconv"
	"testing"
)

func TestPlaybackCacheCapsSize(t *testing.T) {
	var c playbackCache
	for i := 0; i < maxPlaybackShows+10; i++ {
		c.Store(strconv.Itoa(i), i)
	}
	c.mu.Lock()
	n := len(c.m)
	c.mu.Unlock()
	if n > maxPlaybackShows {
		t.Fatalf("playbackCache exceeded cap: got %d, max %d", n, maxPlaybackShows)
	}
	if _, ok := c.Load(strconv.Itoa(maxPlaybackShows + 9)); !ok {
		t.Fatal("expected most recent entry to be present")
	}
}
