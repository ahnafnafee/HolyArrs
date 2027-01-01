package subtitles

import "testing"

func TestTimingChangedPreservesEveryCue(t *testing.T) {
	original := "1\n00:00:01,000 --> 00:00:03,000\nHello.\n"
	if !timingChanged(original, "1\n00:00:02,000 --> 00:00:04,000\nHello.\n") ||
		timingChanged(original, "1\n00:00:02,000 --> 00:00:04,000\nGoodbye.\n") || timingChanged(original, original) {
		t.Fatal("expected to accept only the timing correction")
	}
}

func TestPiecewiseTimingKeepsCuesInsideVideo(t *testing.T) {
	original := "1\n00:00:01,000 --> 00:00:02,000\nFirst.\n\n2\n00:00:05,000 --> 00:00:06,000\nSecond.\n"
	aligned := "1\n00:00:01,500 --> 00:00:02,500\nFirst.\n\n2\n00:00:07,000 --> 00:00:08,000\nSecond.\n"
	if !timingChangedWithin(original, aligned, 8000) || timingChangedWithin(original, aligned, 7000) {
		t.Fatal("expected varying offsets to be accepted only within the video duration")
	}
}
