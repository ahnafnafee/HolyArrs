package importer

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// How far a movie's play length may fall short of the Title's runtime before
// it is held for Review: 15%, or 12 minutes for short ones. Longer is
// looser (50%, at least 30 minutes): extended and director's cuts run long,
// while a far longer file is often a Title matched to the wrong TMDB entry.
const (
	runtimeShare      = 15
	runtimeFloorSecs  = 12 * 60
	runtimeLongShare  = 50
	runtimeLongFloor  = 30 * 60
	runtimeCheckFloor = 20 // minutes; shorter Titles are skipped (shorts vary too much)
)

// LengthOff says when a movie file plays far from the Title's runtime of
// minutes, by the limits above: "" when it is close, or when the play length
// or the runtime is unknown. Downloads wait in Review for it; files already in
// the Library (adopted from disk, #1968) are marked on the Title and in the
// Library's runtime filter.
func LengthOff(facts map[string]any, minutes int) string {
	secs := factInt(facts, "runtime_seconds")
	if secs <= 0 || minutes < runtimeCheckFloor {
		return ""
	}
	want := minutes * 60
	short := max(want*runtimeShare/100, runtimeFloorSecs)
	long := max(want*runtimeLongShare/100, runtimeLongFloor)
	if secs >= want-short && secs <= want+long {
		return ""
	}
	return fmt.Sprintf("it plays %d min but the title runs %d min; check it is the right one", (secs+30)/60, minutes)
}

// nameExcuses are the languages the names show, which a file may hold alone:
// whoever picked a POLISH Release knew. A name that promises more audio (MULTi,
// dual, original kept) excuses none, as a file with only that one broke it,
// unless a track doesn't say its language and may be the missing one.
func nameExcuses(file, relName string, facts map[string]any) []string {
	name := relName
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	}
	p := releasename.Parse(name, releasename.Hints{})
	if p.MoreAudio() && facts["audio_unknown"] != true {
		return nil
	}
	return append(NameLanguages(file), p.Languages...)
}

// noAudioWhy holds a movie or an episode without any sound in Review, before it
// takes the place of a copy that has some. By hand it can still be imported.
const noAudioWhy = "the file holds no audio track"

// silent says whether a file waits for noAudioWhy: it has no sound and the
// checks are on.
func (fr fakeRules) silent(facts map[string]any) bool {
	return fr.on && mediafiles.NoAudioTrack(facts)
}

// holdSilent refuses an episode's step for noAudioWhy, and says whether it did.
func (fr fakeRules) holdSilent(st *mediafiles.PlanStep, facts map[string]any) bool {
	if !fr.silent(facts) {
		return false
	}
	st.Method, st.TargetPath = "refuse", ""
	st.Why = append(st.Why, noAudioWhy)
	return true
}

// heldWhy says why a movie file that passed the fake checks still needs a
// person's look before import: no video or audio track, a play length far from the
// Title's, or a first audio track in a language the Title doesn't use while no
// track carries the Title's language or a wanted one.
// Like the old apps, such a file is not turned down; the download waits in
// Review, where it can be imported anyway or turned down.
// "" when nothing is off or when a fact is unknown.
func heldWhy(facts map[string]any, minutes int, original string, wanted []string) string {
	if facts == nil {
		return ""
	}
	if c, _ := facts["container"].(string); c != "" {
		if n, ok := facts["video_tracks"].(int); ok && n == 0 {
			return "the file holds no video track"
		}
	}
	if mediafiles.NoAudioTrack(facts) {
		return noAudioWhy
	}
	if why := LengthOff(facts, minutes); why != "" {
		return why
	}
	first, _ := facts["first_audio_language"].(string)
	original = strings.ToLower(strings.TrimSpace(original))
	if first != "" && original != "" && !mediafiles.SameLanguage(first, original) && !slices.ContainsFunc(wanted, func(w string) bool { return mediafiles.SameLanguage(w, first) }) &&
		!slices.ContainsFunc(stringList(facts["audio_languages"]), func(l string) bool {
			return mediafiles.SameLanguage(l, original) || slices.ContainsFunc(wanted, func(w string) bool { return mediafiles.SameLanguage(w, l) })
		}) {
		return fmt.Sprintf("the first audio track is %s, not the title's %s", strings.ToUpper(first), strings.ToUpper(original))
	}
	return ""
}
