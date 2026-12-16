package sources

import (
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestIndexerLimitsOver(t *testing.T) {
	now := time.Now()
	l := indexerLimits{minAge: 30, retention: 10, maxSize: 1000}
	cases := []struct {
		r    mediafiles.ReleaseFacts
		over bool
	}{
		{mediafiles.ReleaseFacts{Protocol: "usenet", PublishedAt: now.Add(-time.Minute)}, true},
		{mediafiles.ReleaseFacts{Protocol: "usenet", PublishedAt: now.Add(-24 * 11 * time.Hour)}, true},
		{mediafiles.ReleaseFacts{Protocol: "usenet", PublishedAt: now.Add(-time.Hour)}, false},
		{mediafiles.ReleaseFacts{Protocol: "torrent", PublishedAt: now.Add(-time.Minute)}, false},
		{mediafiles.ReleaseFacts{Protocol: "torrent", Size: 2000 << 20}, true},
		{mediafiles.ReleaseFacts{Protocol: "usenet"}, false},
	}
	for i, c := range cases {
		if got := l.over(c.r, now) != ""; got != c.over {
			t.Errorf("case %d: over %v", i, got)
		}
	}
	if (indexerLimits{}).over(cases[4].r, now) != "" {
		t.Error("no limits refused")
	}
}
