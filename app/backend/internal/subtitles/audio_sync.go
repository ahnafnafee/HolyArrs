package subtitles

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/subtext"
)

// One alignment at a time keeps searches from decoding multiple videos at once.
var audioSyncSlot = make(chan struct{}, 1)

// alignSubtitleToAudio aligns downloaded SRT cues to detected speech in the
// video. Keep the provider's timings if the tool is unavailable, the input
// is outside the library, or the alignment is unsuccessful.
func alignSubtitleToAudio(ctx context.Context, fc *fileCtx, text, format string) (string, bool) {
	bin := os.Getenv("HOLYARRS_SUBTITLE_SYNC_BIN")
	if bin == "" || format != subtext.SRT {
		return text, false
	}
	video := fc.video()
	if !filepath.IsAbs(video) || !importer.InsideReal(fc.lib, video) {
		return text, false
	}
	if fi, err := os.Stat(video); err != nil || !fi.Mode().IsRegular() {
		return text, false
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	select {
	case audioSyncSlot <- struct{}{}:
		defer func() { <-audioSyncSlot }()
	case <-ctx.Done():
		return text, false
	}
	dir, err := os.MkdirTemp("", "holyarrs-subtitle-sync-")
	if err != nil {
		return text, false
	}
	defer os.RemoveAll(dir)
	input, output := filepath.Join(dir, "source.srt"), filepath.Join(dir, "aligned.srt")
	if err := os.WriteFile(input, []byte(text), 0o600); err != nil {
		return text, false
	}
	cmd := exec.CommandContext(ctx, bin, audioSyncArgs(video, input, output)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "OPENBLAS_NUM_THREADS=1", "OMP_NUM_THREADS=1")
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil {
		return text, false
	}
	f, err := os.Open(output)
	if err != nil {
		return text, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, subtext.MaxText+1))
	if err != nil || len(data) > subtext.MaxText {
		return text, false
	}
	clean, err := subtext.Clean(data, format)
	if err != nil || !timingChangedWithin(text, clean, videoLengthMS(ctx, video)) {
		return text, false
	}
	return clean, true
}

func audioSyncArgs(video, input, output string) []string {
	return []string{video, "-i", input, "-o", output, "--vad", "webrtc", "--split-penalty", "14",
		"--skip-infer-framerate-ratio", "--max-offset-seconds", "20", "--skip-sync-on-low-quality",
		"--encoding", "utf-8", "--output-encoding", "utf-8"}
}

func videoLengthMS(ctx context.Context, video string) int64 {
	probe, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	data, err := exec.CommandContext(probe, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", video).Output()
	if err != nil {
		return 0
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
	if err != nil || !(seconds > 0 && seconds < 86400) {
		return 0
	}
	return int64(seconds * 1000)
}

func timingChanged(original, aligned string) bool {
	return timingChangedWithin(original, aligned, 0)
}

func timingChangedWithin(original, aligned string, durationMS int64) bool {
	before, err := subtext.ParseCues(original, subtext.SRT)
	if err != nil {
		return false
	}
	after, err := subtext.ParseCues(aligned, subtext.SRT)
	if err != nil || len(before) != len(after) {
		return false
	}
	changed := false
	for i, cue := range before {
		if strings.TrimSpace(cue.Text) != strings.TrimSpace(after[i].Text) ||
			after[i].EndMS <= after[i].StartMS || (durationMS > 0 && after[i].EndMS > durationMS+500) {
			return false
		}
		for _, delta := range []int64{after[i].StartMS - cue.StartMS, after[i].EndMS - cue.EndMS} {
			changed = changed || delta >= 250 || delta <= -250
		}
	}
	return changed
}
