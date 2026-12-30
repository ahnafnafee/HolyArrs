package sources

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// refuseLive refuses a passing torrent that is already in a Downloader and not
// over yet, a stalled one included. Sending it again cannot help, so the search
// goes on to the next best Release. A listing without an info hash is known by
// its Source, name and size, or by the hash an earlier send of it learned.
func (s *Searcher) refuseLive(ctx context.Context, all []found, vs []mediafiles.Verdict) {
	if s.LiveTorrents == nil || !slices.ContainsFunc(vs, func(v mediafiles.Verdict) bool { return v.Passed }) {
		return
	}
	live, err := s.LiveTorrents(ctx)
	if err != nil || len(live) == 0 {
		return
	}
	var sent map[listingKey]bool
	for i := range vs {
		it := all[i].item
		if !vs[i].Passed || it.Protocol != "torrent" {
			continue
		}
		var has bool
		held := func(h string) bool { _, ok := live[h]; return ok }
		hashes := []string{strings.ToLower(listingHash(it.InfoHash, it.Link))}
		if hashes[0] != "" {
			has = held(hashes[0])
		} else {
			if sent == nil {
				sent = listingKeys(ctx, s.Store.Read(), slices.Collect(maps.Values(live)))
			}
			key := listingKey{all[i].src.ID, it.Title, it.Size}
			hashes = slices.DeleteFunc(learnedHashes(ctx, s.Store.Read(), key), func(h string) bool { return !held(h) })
			has = sent[key] || len(hashes) > 0
		}
		// A pack listed once per episode is fetched once: this episode can join it.
		if has && len(hashes) > 0 && s.SharesTorrent != nil {
			has = slices.ContainsFunc(hashes, func(h string) bool { return !s.SharesTorrent(ctx, vs[i].SlotIDs, h) })
		}
		if has {
			vs[i].Passed, vs[i].Outcome, vs[i].HoldUntil = false, "refused", nil
			vs[i].Reasons = append(vs[i].Reasons, mediafiles.Reason{Step: "hard", Rule: "already_downloading", Effect: "fail",
				Detail: "this torrent is already in the Downloader"})
		}
	}
}

// restSlot is where a Slot goes when its search chose nothing. One whose
// download is still in the Downloader goes back to stalled: left wanted, its
// files would not be imported when the download comes back to life.
func (s *Searcher) restSlot(ctx context.Context, sl *mediafiles.Slot, from mediafiles.SlotState, hasFile bool) mediafiles.SlotState {
	if sl.ActiveDownloadID != nil && s.DownloadLive != nil && s.DownloadLive(ctx, *sl.ActiveDownloadID) {
		return mediafiles.SlotStalled
	}
	// Another search by hand had already taken it for its File gone from disk.
	if from == mediafiles.SlotSearching && sl.LastReason != nil && *sl.LastReason == searchingGone {
		from = mediafiles.SlotInLibrary
	}
	return restSlotState(from, hasFile)
}
