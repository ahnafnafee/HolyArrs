package sources

import (
	"context"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// ReuseWindow is how long a Slot's last search results may answer the
// search that follows a failed Download. Within it the next Release is
// picked from those results, so no Source is asked again; after it, or when
// none of them passes, every Source is searched as usual. The old apps
// always search again.
const ReuseWindow = 15 * time.Minute

// reuseParam marks a search queued after a failed Download.
const reuseParam = "reuse_recent"

// recentFound turns the Releases of the Slot's newest search back into
// candidates when that search is younger than ReuseWindow. Releases turned
// down, and those from a Source that is no longer enabled, are left out. A
// feed check is no search of the Slot, so it never stands in for one here; what
// RSS Sources still have for the Slot is weighed beside the results (feedLosers).
func (s *Searcher) recentFound(ctx context.Context, c slotCtx, now time.Time) []found {
	db, slotID := s.Store.Read(), c.sl.ID
	var jobID int64
	var newest string
	err := db.QueryRowContext(ctx, `SELECT r.job_id, max(r.created_at) FROM releases r JOIN json_each(r.matched_slot_ids) j
		WHERE j.value = ? AND r.job_id IS NOT NULL AND r.found_by != 'feed'
		GROUP BY r.job_id ORDER BY r.job_id DESC LIMIT 1`, slotID).Scan(&jobID, &newest)
	if err != nil || newest < database.FormatTime(now.Add(-ReuseWindow)) {
		return nil
	}
	rels, err := database.Select[domain.Release](ctx, db, "releases", "job_id = ? AND state != 'turned_down' ORDER BY id", jobID)
	if err != nil {
		return nil
	}
	srcs := map[int64]*domain.Source{}
	var out []found
	for _, rel := range rels {
		if TurnedDownFor(rel, slotID) {
			continue
		}
		src, ok := srcs[rel.SourceID]
		if !ok {
			var got domain.Source
			if database.Get(ctx, db, "sources", rel.SourceID, &got) == nil && got.State == "enabled" {
				src = &got
			}
			srcs[rel.SourceID] = src
		}
		if src == nil {
			continue
		}
		out = append(out, foundAgain(rel, *src))
	}
	if len(out) == 0 {
		return nil
	}
	lost, _ := s.feedLosers(ctx, c.ti, c.ver.ID, []int64{slotID}, askFirst, mediafiles.CleanTags(c.pr.Body.Tags))
	return dedupe(append(out, lost...))
}

// foundAgain turns a stored Release of src back into a candidate.
func foundAgain(rel domain.Release, src domain.Source) found {
	it := Item{Title: rel.Name, Link: rel.LinkRef, Size: rel.Size, Protocol: rel.Protocol, Seeders: rel.Seeders, Peers: rel.Peers}
	if rel.PublishedAt != nil {
		it.Published = *rel.PublishedAt
	}
	if rel.InfoHash != nil {
		it.InfoHash = *rel.InfoHash
	}
	it.readStored(rel.Parsed, src)
	why, _ := idReason(rel, "fail")
	it.Fake = fakeBefore(rel)
	return found{src: src, item: it, relID: rel.ID, byID: mediafiles.MatchedByID(rel), otherID: why}
}

// feedLosers finds the stored Releases of RSS Sources that lost a pick for one
// of the Slots, so a search can take one when the winner's Download failed.
// The feed check looks at each Release once and nothing can search an RSS
// Source, so without this they are never looked at again. The Source must
// still be on and serve the copy. Left out are Releases that had a Download,
// were turned down, or that a person removed from the Held list, and those
// chosen before that could not be sent. The Slot's own verdict decides, so one
// that another copy of the title refused still counts as a loser here.
func (s *Searcher) feedLosers(ctx context.Context, ti mediafiles.Title, versionID int64, slots []int64, pass askPass, ruleTags []string) ([]found, error) {
	if len(slots) == 0 {
		return nil, nil
	}
	srcs, err := database.Select[domain.Source](ctx, s.Store.Read(), "sources", anyState+" ORDER BY priority, id")
	if err != nil {
		return nil, err
	}
	cp, err := s.copySourcesOf(ctx, ti, versionID, srcs)
	if err != nil {
		return nil, err
	}
	var out []found
	for _, src := range srcs {
		if src.Format != "rss" || src.State != "enabled" || !src.UseFor.Feed || !pass.takes(src) ||
			!cp.takes(src.Tags, ruleTags) || !mediafiles.RulesTakeSource(src.Tags, ruleTags) {
			continue
		}
		rels, err := database.Select[domain.Release](ctx, s.Store.Read(), "releases", `source_id = ? AND found_by = 'feed' AND state IN ('passed_over', 'refused')
			AND json_extract(verdict, '$.removed_by_hand') IS NULL AND json_extract(verdict, '$.turned_down_slot_ids') IS NULL
			AND NOT EXISTS (SELECT 1 FROM downloads d WHERE d.release_id = releases.id)
			AND EXISTS (SELECT 1 FROM json_each(?) j WHERE json_extract(releases.verdict, '$.by_slot."' || j.value || '".outcome') = 'passed_over')
			AND NOT EXISTS (SELECT 1 FROM json_each(?) j WHERE json_extract(releases.verdict, '$.by_slot."' || j.value || '".outcome') = 'chosen')
			ORDER BY id`, src.ID, jsonText(slots), jsonText(slots))
		if err != nil {
			return nil, err
		}
		for _, rel := range rels {
			f := foundAgain(rel, src)
			f.lost = true
			out = append(out, f)
		}
	}
	return out, nil
}
