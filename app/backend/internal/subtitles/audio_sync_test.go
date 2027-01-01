package subtitles

import "testing"

func TestTimingChangedPreservesEveryCue(t *testing.T) {
	original := "1\n00:00:01,000 --> 00:00:03,000\nHello.\n"
	if !timingChanged(original, "1\n00:00:02,000 --> 00:00:04,000\nHello.\n") ||
		timingChanged(original, "1\n00:00:02,000 --> 00:00:04,000\nGoodbye.\n") || timingChanged(original, original) {
		t.Fatal("expected to accept only the timing correction")
	}
}
