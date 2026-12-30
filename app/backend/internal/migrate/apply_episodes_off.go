package migrate

import (
	"fmt"
	"log/slog"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// keepEpisodesOff switches off here the episodes switched off in the old app,
// for the main copy and a merged 4K one, and says which were left on.
func (r *run) keepEpisodesOff(id int64, t *TitlePlan, fk *FourKPlan) string {
	if t.Kind != "show" {
		return ""
	}
	off, open := r.offHere(id, t.numbering, t.EpisodesOff)
	bySeason := map[int][]int{}
	for _, e := range off {
		bySeason[e.Season] = append(bySeason[e.Season], e.Episode)
	}
	for n, eps := range bySeason {
		_ = shows.New(r.m.Library).SkipEpisodes(r.ctx, id, n, eps, r.by) // a season the show does not have is fine
	}
	if fk != nil {
		off4K, more := r.offHere(id, fk.numbering, fk.EpisodesOff)
		open = max(open, more)
		_ = r.applyFourKShowKeep(id, fk, off4K)
	}
	if open == 0 {
		return ""
	}
	return fmt.Sprintf("; %d episodes switched off in the old app were not found here and are left on, as their numbers are other episodes here", open)
}

// offHere is the old app's switched-off episodes by their numbers here. The
// two may number a show otherwise, so each is found by its air day and name;
// with no episode list from the old app its numbers are taken as they are.
func (r *run) offHere(id int64, numbering []OldEpisode, off []sources.EpisodeNumber) (here []sources.EpisodeNumber, open int) {
	if len(off) == 0 || len(numbering) == 0 {
		return off, 0
	}
	eps, err := mediafiles.TitleEpisodes(r.ctx, r.m.Store.Read(), id)
	if err != nil {
		slog.Warn("import: switched-off episodes go by the old app's numbers", "title", id, "error", err)
		return off, 0
	}
	nums := make([][2]int, len(off))
	for i, e := range off {
		nums[i] = [2]int{e.Season, e.Episode}
	}
	found, open := library.OldNumbersHere(eps, numbering, nums)
	for _, n := range found {
		here = append(here, sources.EpisodeNumber{Season: n[0], Episode: n[1]})
	}
	return here, open
}
