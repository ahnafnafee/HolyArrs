package library

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// AudioPlan is what a plugin must do to a file's audio tracks. The numbers
// count the audio tracks only, from 0 in file order, as ffmpeg's 0:a:N does.
type AudioPlan struct {
	// Keep are the audio tracks the new file holds, in order.
	Keep []int `json:"keep"`
	// Default is the one audio track marked default in the new file; -1
	// leaves the marks as they are.
	Default int `json:"default"`
}

// trackLanguage is a track's language as a two-letter code; "" when the
// file names none or only the container's default.
func trackLanguage(t mediafiles.Track) string {
	if t.Untagged {
		return ""
	}
	l, _ := mediafiles.NormalizeLanguage(t.Language)
	return l
}

// planAudio works out the audio tracks a recipe keeps and marks, and says
// whether that changes the file. A track whose language is not known is
// kept, and so is every track when none would be left.
func planAudio(tracks []mediafiles.Track, r mediafiles.ProcessRecipe, folderLangs []string) (AudioPlan, bool) {
	audio := tracksOfKind(tracks, "audio")
	plan := AudioPlan{Default: -1}
	for i, t := range audio {
		l := trackLanguage(t)
		if !r.KeepAudio || len(folderLangs) == 0 || l == "" || l == r.DefaultAudio || slices.Contains(folderLangs, l) {
			plan.Keep = append(plan.Keep, i)
		}
	}
	if len(plan.Keep) == 0 {
		plan.Keep = nil
		for i := range audio {
			plan.Keep = append(plan.Keep, i)
		}
	}
	if r.DefaultAudio != "" {
		for _, i := range plan.Keep {
			if trackLanguage(audio[i]) == r.DefaultAudio {
				plan.Default = i
				break
			}
		}
	}
	change := len(plan.Keep) < len(audio)
	if plan.Default >= 0 {
		for _, i := range plan.Keep {
			if audio[i].Default != (i == plan.Default) {
				change = true
			}
		}
	}
	return plan, change
}

// lengthSlack is how far the new file's length may stray from the original's:
// a remux keeps every frame, so more means the plugin lost part of the video.
const lengthSlack = 100 // 1 %

func tracksOfKind(tracks []mediafiles.Track, kind string) []mediafiles.Track {
	var out []mediafiles.Track
	for _, t := range tracks {
		if t.Kind == kind {
			out = append(out, t)
		}
	}
	return out
}

// checkProcessed says why a plugin's file must not replace the original:
// the video, its length or the subtitle tracks changed, or the audio tracks
// are not the ones the plan asked for. nil when it may.
func checkProcessed(orig, made mediafiles.Info, plan AudioPlan) error {
	ov, mv := tracksOfKind(orig.Tracks, "video"), tracksOfKind(made.Tracks, "video")
	switch {
	case len(mv) == 0:
		return errors.New("the new file has no video")
	case len(mv) != len(ov) || mv[0].Format != ov[0].Format:
		return errors.New("the new file's video is not the original's")
	case orig.Duration <= 0 || made.Duration <= 0:
		return errors.New("the length of the new file or the original could not be read")
	}
	if d := made.Duration - orig.Duration; d.Abs() > orig.Duration/lengthSlack {
		return fmt.Errorf("the new file is %s long, the original %s", made.Duration.Round(time.Second), orig.Duration.Round(time.Second))
	}
	if len(tracksOfKind(made.Tracks, "subtitle")) != len(tracksOfKind(orig.Tracks, "subtitle")) {
		return errors.New("the new file's subtitle tracks are not the original's")
	}
	oa, ma := tracksOfKind(orig.Tracks, "audio"), tracksOfKind(made.Tracks, "audio")
	if len(ma) != len(plan.Keep) {
		return fmt.Errorf("the new file has %d audio tracks, %d were asked for", len(ma), len(plan.Keep))
	}
	for n, i := range plan.Keep {
		if i >= len(oa) || trackLanguage(ma[n]) != trackLanguage(oa[i]) {
			return errors.New("the new file's audio tracks are not the ones asked for, in order")
		}
		if plan.Default >= 0 && ma[n].Default != (i == plan.Default) {
			return errors.New("the new file's default audio track is not the one asked for")
		}
	}
	return nil
}

// folderRecipe checks what a plugin changes after import in a folder:
// a known language for the default audio track, and videos only.
func folderRecipe(folderKind string, r mediafiles.ProcessRecipe) (mediafiles.ProcessRecipe, error) {
	if r.Empty() {
		return mediafiles.ProcessRecipe{}, nil
	}
	if folderKind == "music" {
		return mediafiles.ProcessRecipe{}, fmt.Errorf("%w: a music folder changes nothing after import", ErrCopyChoice)
	}
	if r.DefaultAudio != "" {
		l, err := folderAudio(folderKind, []string{r.DefaultAudio})
		if err != nil {
			return mediafiles.ProcessRecipe{}, err
		}
		if len(l) != 1 {
			return mediafiles.ProcessRecipe{}, fmt.Errorf("%w: one language for the default audio track", ErrCopyChoice)
		}
		r.DefaultAudio = l[0]
	}
	return r, nil
}
