package music

import (
	"testing"
	"time"
)

func TestPackageSyncWantPrunesExpired(t *testing.T) {
	s := &PackageSync{
		synced: true,
		wants:  make(chan string, 4),
		wanted: map[string]time.Time{
			"expired": time.Now().Add(-wantAgain - time.Minute),
			"fresh":   time.Now(),
		},
	}
	s.want("new-artist")
	if _, ok := s.wanted["expired"]; ok {
		t.Fatal("expected expired entry to be pruned from s.wanted")
	}
	if _, ok := s.wanted["fresh"]; !ok {
		t.Fatal("expected fresh entry to stay in s.wanted")
	}
	if _, ok := s.wanted["new-artist"]; !ok {
		t.Fatal("expected new-artist to be recorded in s.wanted")
	}
}
