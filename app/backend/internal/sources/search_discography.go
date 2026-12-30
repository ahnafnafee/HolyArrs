package sources

import (
	"context"
	"slices"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// sendAlbum asks for a chosen Release to be sent. A whole discography goes to
// the artist's other wanted albums first: it is one download, and once it is in
// the Downloader no other search can take it.
func (s *Searcher) sendAlbum(ctx context.Context, by domain.Actor, jobID *int64, slotID, releaseID int64) {
	// A person who leaves the page meanwhile still gets what they chose.
	ctx = context.WithoutCancel(ctx)
	s.shareDiscography(ctx, by, jobID, slotID, releaseID)
	if s.OnChosen != nil {
		s.OnChosen(ctx, slotID, releaseID)
	}
}

// shareDiscography chooses a discography just chosen for one album for the
// other albums of the same Version too, each judged on its own. It takes the
// albums that are looking or being searched now, and those waiting on the same
// listing. A download fills one Version, so another Version is left out.
func (s *Searcher) shareDiscography(ctx context.Context, by domain.Actor, jobID *int64, slotID, releaseID int64) {
	rules := s.musicRules(ctx)
	if !rules.discography {
		return
	}
	f, ok := s.storedFound(ctx, releaseID, true)
	if !ok || !isDiscography(f.item.Title, f.item.Size) {
		return
	}
	c, err := s.loadSlot(ctx, slotID)
	if err != nil || c.ti.Kind != "artist" {
		return
	}
	parts, err := mediafiles.AlbumsToFill(ctx, s.Store.Read(), c.ver.ID)
	if err != nil {
		return
	}
	waits := append(s.waitsOn(ctx, c.ver.ID, f), releaseID)
	for _, id := range parts {
		var part mediafiles.Part
		if c.it.PartID != nil && *c.it.PartID == id || mediafiles.LoadPart(ctx, s.Store.Read(), id, &part) != nil {
			continue
		}
		set, err := s.loadAlbum(ctx, c.ti, c.ver, part)
		if err != nil {
			continue
		}
		for _, t := range set.tracks {
			if t.sl == nil {
				continue
			}
			switch st := t.sl.State; {
			case st == mediafiles.SlotSearching, t.kept && slices.Contains(lookingNow, st),
				t.kept && st == mediafiles.SlotHeld && t.sl.HeldReleaseID != nil && slices.Contains(waits, *t.sl.HeldReleaseID):
				set.target[t.sl.ID] = true
			}
		}
		if len(set.target) == 0 {
			continue
		}
		// A person may turn it down meanwhile.
		if f, ok = s.storedFound(ctx, releaseID, true); !ok {
			return
		}
		f.taken = true
		all := []found{f}
		_, vs := s.judgeAlbum(ctx, set, all, false, false, rules)
		if !vs[0].Passed || vs[0].PolicyHold {
			continue
		}
		// It is being sent now, so no wait applies.
		vs[0].HoldUntil = nil
		picks := s.pickShow(ctx, all, vs, time.Now().UTC())
		s.settlePicks(ctx, by, jobID, c.ti.ID, set.labels(), all, vs, []int64{releaseID}, picks, "Album search", "", nil)
	}
}

// lockDiscography lets one album search, pick or feed check settle at a time
// while whole discographies are taken: two that each choose the same one for
// their own album would send it twice. It returns the unlock.
func (s *Searcher) lockDiscography(ctx context.Context) func() {
	if Setting(ctx, s.Store.Read(), SettingDiscography) != "true" {
		return func() {}
	}
	s.discographyMu.Lock()
	return s.discographyMu.Unlock
}

// isDiscography says whether a Release names a whole discography.
func isDiscography(name string, size int64) bool {
	return releasename.Parse(name, releasename.Hints{Size: size, Music: true}).Kind.Value == releasename.KindDiscography
}

// shareWait makes a search that will hold a discography wait on the one another
// album of the Version already waits on, so that one send fills them all.
func (s *Searcher) shareWait(ctx context.Context, versionID int64, all []found, rels []mediafiles.ReleaseFacts, picks []showPick) {
	for _, pk := range picks {
		if !pk.held || rels[pk.idx].Parse.Kind.Value != releasename.KindDiscography {
			continue
		}
		if ids := s.waitsOn(ctx, versionID, all[pk.idx]); len(ids) > 0 {
			all[pk.idx].relID = ids[0]
		}
	}
}

// waitsOn lists the held Releases of a Version that are the same listing as f:
// each search stores its own row for what it finds.
func (s *Searcher) waitsOn(ctx context.Context, versionID int64, f found) []int64 {
	db := s.Store.Read()
	ids, err := mediafiles.HeldReleasesOfVersion(ctx, db, versionID)
	if err != nil || len(ids) == 0 {
		return nil
	}
	held, err := heldReleases(ctx, db, ids)
	if err != nil {
		return nil
	}
	var out []int64
	hash := strings.ToLower(listingHash(f.item.InfoHash, f.item.Link))
	for _, h := range held {
		theirs := ""
		if h.InfoHash != nil {
			theirs = *h.InfoHash
		}
		theirs = strings.ToLower(listingHash(theirs, h.LinkRef))
		same := h.SourceID == f.src.ID && h.Name == f.item.Title && h.Size == f.item.Size
		if hash != "" && theirs != "" {
			same = hash == theirs
		}
		if same {
			out = append(out, h.ID)
		}
	}
	return out
}
