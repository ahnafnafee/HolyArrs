package downloads

import (
	"fmt"
	"sort"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// labelLine names an episode line: S01E02, or for a track Track 02 or
// Disc 2 track 03.
func labelLine(e *EpisodeLine, kind string) {
	e.Label = fmt.Sprintf("S%02dE%02d", e.Season, e.Episode)
	if kind == "track" {
		e.Track = true
		e.Label = fmt.Sprintf("Track %02d", e.Episode)
		if e.Season > 1 {
			e.Label = fmt.Sprintf("Disc %d track %02d", e.Season, e.Episode)
		}
	}
}

// SortLines puts episode lines in season and episode order.
func SortLines(out []EpisodeLine) {
	sort.Slice(out, func(i, j int) bool {
		if out[i].Season != out[j].Season {
			return out[i].Season < out[j].Season
		}
		return out[i].Episode < out[j].Episode
	})
}

// Covers names the episodes in a short line: "S01E02 The Mill" for one,
// "S01E01-E03, 3 episodes" for a run in one season, else the first few.
func Covers(eps []EpisodeLine) string {
	switch len(eps) {
	case 0:
		return ""
	case 1:
		return strings.TrimSpace(eps[0].Label + " " + eps[0].Name)
	}
	if eps[0].Track {
		// An album: "12 tracks", or "2 discs, 20 tracks".
		discs := map[int]bool{}
		for _, e := range eps {
			discs[e.Season] = true
		}
		if len(discs) > 1 {
			return fmt.Sprintf("%d discs, %d tracks", len(discs), len(eps))
		}
		return fmt.Sprintf("%d tracks", len(eps))
	}
	run := true
	for i := 1; i < len(eps); i++ {
		run = run && eps[i].Season == eps[0].Season && eps[i].Episode == eps[i-1].Episode+1
	}
	if run {
		return fmt.Sprintf("%s-E%02d, %d episodes", eps[0].Label, eps[len(eps)-1].Episode, len(eps))
	}
	var labels []string
	for i, e := range eps {
		if i == 4 {
			labels = append(labels, fmt.Sprintf("and %d more", len(eps)-4))
			break
		}
		labels = append(labels, e.Label)
	}
	return strings.Join(labels, ", ") + fmt.Sprintf(" (%d episodes)", len(eps))
}

// phaseOfMany is a show download's phase once the Downloader is done:
// the most pressing place among its Slots (importing, then needs a
// decision, then waiting), done when every Slot has settled.
func phaseOfMany(d domain.Download, eps []EpisodeLine) string {
	p := phase(d, "")
	if p != "done" || len(eps) == 0 {
		return p
	}
	has := map[string]bool{}
	for _, e := range eps {
		if e.elsewhere {
			continue
		}
		has[phase(d, e.State)] = true
	}
	for _, p := range []string{"importing", "needs_a_decision", "waiting_to_import"} {
		if has[p] {
			return p
		}
	}
	if len(has) == 1 && has["import_refused"] {
		return "import_refused"
	}
	return "done"
}

// showText says in plain words where the episodes of a finished show
// download are: "2 of 3 episodes in the library; S01E03 looks again."
func showText(ph string, eps []EpisodeLine) string {
	in, decide, again := 0, []string{}, []string{}
	for _, e := range eps {
		switch mediafiles.SlotState(e.State) {
		case mediafiles.SlotInLibrary, mediafiles.SlotBetterWanted:
			in++
		case mediafiles.SlotNeedsADecision:
			decide = append(decide, e.Label)
		case mediafiles.SlotWanted, mediafiles.SlotRejected, mediafiles.SlotSearching, mediafiles.SlotChosen, mediafiles.SlotHeld, mediafiles.SlotFailed:
			again = append(again, e.Label)
		}
	}
	if len(eps) < 2 {
		return ""
	}
	noun := "episodes"
	if eps[0].Track {
		noun = "tracks"
	}
	parts := []string{fmt.Sprintf("%d of %d %s in the library", in, len(eps), noun)}
	if len(decide) > 0 {
		parts = append(parts, strings.Join(decide, ", ")+" "+map[bool]string{true: "needs", false: "need"}[len(decide) == 1]+" a decision")
	}
	if len(again) > 0 {
		parts = append(parts, strings.Join(again, ", ")+" "+map[bool]string{true: "looks", false: "look"}[len(again) == 1]+" for another copy")
	}
	if ph == "importing" {
		return "HolyArrs is putting the files in the library."
	}
	return strings.Join(parts, "; ") + "."
}
