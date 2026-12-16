package sources

import "testing"

func TestEstimatedBitrate(t *testing.T) {
	// 4.5 GB over 100 minutes is 6 Mbps.
	if got := estimatedBitrate(4_500_000_000, map[string]any{runtimeKey: float64(100)}); got != 6_000_000 {
		t.Errorf("got %d", got)
	}
	if got := estimatedBitrate(4_500_000_000, map[string]any{}); got != 0 {
		t.Errorf("no runtime: got %d", got)
	}
}
