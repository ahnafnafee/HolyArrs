package importer

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// showJoin is a show import about to be planned. A release a person picked may
// hold more than the episodes it was picked for (a pack picked from one
// episode, a torrent that grew), so the other missing episodes its files name
// join the download first and are imported with it.
type showJoin struct {
	d             *domain.Download
	dr            domain.Downloader
	t             *ShowTarget
	root          string
	cands         []Candidate
	ver           mediafiles.Version
	ti            mediafiles.Title
	items         []mediafiles.Item
	slotOf        map[int64]int64
	slots         map[int64]*showSlot
	early, dryRun bool
	by            domain.Actor
}

// mayJoin says other episodes may join this download: a person picked its
// release, it is whole, and the show is kept up to date.
func (im *Importer) mayJoin(ctx context.Context, d domain.Download, ti mediafiles.Title, early bool) (bool, error) {
	if early || ti.Kind != "show" || !ti.KeepUpToDate || d.PackFiles != nil || d.ReleaseID == nil {
		return false, nil
	}
	return im.Store.HasEventFor(ctx, "release_chosen_by_hand", *d.ReleaseID)
}

// doneEarly says every episode a download was picked for came in while it was
// still downloading, and others may join now that it is whole.
func (im *Importer) doneEarly(ctx context.Context, d domain.Download, dr domain.Downloader, ti mediafiles.Title) bool {
	_, placed, _ := im.importedEarly(ctx, d, dr)
	may, err := im.mayJoin(ctx, d, ti, false)
	return placed && may && err == nil
}

// joinWanted adds the other missing episodes the files name to the download,
// or in a dry run only to its plan (what a check plugin and Review see). An
// import with no Slot waiting and none joining ends here.
func (im *Importer) joinWanted(ctx context.Context, j showJoin) error {
	may, err := im.mayJoin(ctx, *j.d, j.ti, j.early)
	if err != nil {
		return err
	}
	if may && j.t.ReleaseName != "" {
		if err := im.join(ctx, j); err != nil {
			return err
		}
	}
	if !j.dryRun && !anyLive(j.slots) {
		return im.noneLive(ctx, *j.d, j.dr, j.early)
	}
	return nil
}

func (im *Importer) join(ctx context.Context, j showJoin) error {
	open, err := openSlots(ctx, im.Store.Read(), j)
	if err != nil || len(open) == 0 {
		return err
	}
	more := joining(j, open)
	if len(more) == 0 {
		return nil
	}
	if j.dryRun {
		j.t.Episodes = wantedToo(j, more)
		return nil
	}
	joined, err := im.joinSlots(ctx, *j.d, more, j.by)
	if err != nil || len(joined) == 0 {
		return err
	}
	j.d.SlotIDs = append(slices.Clone(j.d.SlotIDs), joined...)
	now, _, _, err := readShowSlots(ctx, im.Store.Read(), *j.d)
	if err != nil {
		return err
	}
	for _, id := range joined {
		j.slots[id] = now[id]
		im.publish("slot", map[string]any{"id": id, "state": mediafiles.SlotDownloading})
	}
	j.t.Episodes = showEpisodes(j.items, j.slotOf, j.slots, false)
	return nil
}

// joining lists the open Slots a file of the download fills. The files must
// count episodes as the library does: none joins unless a picked episode is
// found by its file's own numbers, not only as what the release was grabbed as.
func joining(j showJoin, open map[int64]bool) []int64 {
	probe := *j.t
	probe.Episodes = wantedToo(j, slices.Collect(maps.Keys(open)))
	probe.seen, probe.oneVideo = seenCands(*j.d), videoFiles(j.cands, probe.names()...) == 1
	sure, picked := false, map[string]bool{}
	var more []int64
	for _, st := range PlanEpisodes(j.cands, probe) {
		if st.Method != "hardlink" || slices.ContainsFunc(st.Why, func(w string) bool { return strings.Contains(w, "(grabbed as ") }) {
			continue
		}
		there := j.whole(st.SourceFile)
		for _, id := range st.TargetSlotIDs {
			if j.slots[id] != nil {
				sure, picked[st.SourceFile] = true, true
			}
			if open[id] && there {
				more = append(more, id)
			}
		}
	}
	if !sure {
		return nil
	}
	slices.Sort(more)
	// The files of the picked episodes go first, so a full disk holds back a
	// joining one and never those.
	slices.SortStableFunc(j.cands, func(a, b Candidate) int {
		switch {
		case picked[a.Path] == picked[b.Path]:
			return 0
		case picked[a.Path]:
			return -1
		}
		return 1
	})
	return more
}

// whole says a file is here and complete. One switched off in the Downloader
// can lie there at its full size with holes in it, so a Downloader that tells
// each file's progress must call it done. A file that is not whole does not
// bring its episode along: that would hold it back from searching.
func (j showJoin) whole(file string) bool {
	if _, err := os.Stat(file); err != nil || copyInProgress(j.cands, file) {
		return false
	}
	tells := slices.ContainsFunc(j.d.FilesSeen, func(f domain.SeenFile) bool { return f.Progress > 0 })
	return !tells || !slices.ContainsFunc(j.d.FilesSeen, func(f domain.SeenFile) bool {
		return f.Progress < 1 && inSameNamedFolder(filepath.Join(j.root, filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/")))) == file
	})
}

// wantedToo is the show's episodes with the download's own and these Slots wanted.
func wantedToo(j showJoin, ids []int64) []Episode {
	eps := showEpisodes(j.items, j.slotOf, j.slots, true)
	for i := range eps {
		eps[i].Wanted = eps[i].Wanted || slices.Contains(ids, eps[i].SlotID)
	}
	return eps
}

func anyLive(slots map[int64]*showSlot) bool {
	for _, ss := range slots {
		if ss.live {
			return true
		}
	}
	return false
}
