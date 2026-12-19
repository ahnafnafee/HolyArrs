package importer

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer/tags"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// IsSample says a file is a sample clip, not the full video.
func IsSample(path string, p releasename.Result) bool { return isSample(path, p) }

func isSample(path string, p releasename.Result) bool {
	if p.Has("sample") {
		return true
	}
	for _, part := range strings.Split(filepath.ToSlash(strings.ToLower(path)), "/") {
		if part == "sample" || part == "samples" {
			return true
		}
	}
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	for _, w := range strings.FieldsFunc(base, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if w == "sample" {
			return true
		}
	}
	return false
}

func sampleByLength(facts map[string]any, minutes int) bool {
	secs := factInt(facts, "runtime_seconds")
	if secs <= 0 {
		return false
	}
	if secs < 15 {
		return true
	}
	if minutes <= 0 {
		return false
	}
	least := 15
	switch {
	case minutes > 30:
		least = 10 * 60
	case minutes > 10:
		least = 5 * 60
	case minutes > 3:
		least = 90
	}
	return secs < least
}

func lengthWords(secs int) string {
	if secs < 120 {
		return strconv.Itoa(secs) + " seconds"
	}
	return strconv.Itoa(secs/60) + " minutes"
}

// tooLongForTrack says why a music file cannot be the track it was matched to: it plays far longer (over 1.5 times and 2 minutes more), as a whole-album rip does. Either length unknown (0) passes.
func tooLongForTrack(fileMS, trackMS int) string {
	if fileMS <= 0 || trackMS <= 0 || fileMS*2 <= trackMS*3 || fileMS-trackMS <= 120_000 {
		return ""
	}
	return "the file plays " + lengthWords(fileMS/1000) + " but the track is " + lengthWords(trackMS/1000) + "; likely a whole album in one file"
}

// wholeAlbumFile says why a music file is a whole album rather than the track it was matched to: one audio file with a cue sheet beside it for an album of three or more tracks, or a play length far over the tracks it targets.
func wholeAlbumFile(music bool, st mediafiles.PlanStep, slots map[int64]*showSlot, cands []Candidate) string {
	if !music {
		return ""
	}
	audio, cue := 0, false
	for _, c := range cands {
		ext := strings.ToLower(filepath.Ext(c.Path))
		if audioExt[ext] {
			audio++
		}
		cue = cue || ext == ".cue"
	}
	if audio == 1 && cue && len(slots) >= 3 {
		return "one audio file with a cue sheet: the whole album in one file, not one file per track"
	}
	want := 0
	for _, id := range st.TargetSlotIDs {
		if ss := slots[id]; ss != nil && ss.it.LengthMS != nil {
			want += *ss.it.LengthMS
		}
	}
	return tooLongForTrack(tags.LengthFile(st.SourceFile), want)
}

// allSlotIDs lists every Slot a download fills.
func allSlotIDs(slots map[int64]*showSlot) []int64 {
	ids := make([]int64, 0, len(slots))
	for id := range slots {
		ids = append(ids, id)
	}
	return ids
}
