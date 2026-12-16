package downloads

import (
	"context"
	"testing"
	"time"
)

func TestEpisodeLinesAndDecisionsBatch(t *testing.T) {
	w, m, _, id := slowFolder(t, 0, 10*time.Millisecond)
	a := &Web{Store: w.s, Downloads: m}
	out, err := a.decisions(context.Background(), 0)
	if err != nil || len(out) == 0 {
		t.Fatalf("decisions err=%v len=%d", err, len(out))
	}
	found := false
	for _, dv := range out {
		if dv.DownloadID != nil && *dv.DownloadID == id {
			found = true
			if dv.ReleaseName == "" {
				t.Fatalf("expected ReleaseName to be populated: %+v", dv)
			}
		}
	}
	if !found {
		t.Fatalf("download %d not found in decisions", id)
	}

	// Empty and unknown slot IDs return empty slice cleanly.
	if got := episodeLines(context.Background(), w.s.Read(), nil); len(got) != 0 {
		t.Fatalf("expected 0 lines for nil, got %+v", got)
	}
	if got := episodeLines(context.Background(), w.s.Read(), []int64{out[0].SlotID, out[0].SlotID}); len(got) > 1 {
		t.Fatalf("expected deduplicated lines, got %+v", got)
	}
}
