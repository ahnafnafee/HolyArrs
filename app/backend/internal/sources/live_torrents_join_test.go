package sources

import (
	"context"
	"slices"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A torrent another episode downloads passes only when this episode can join it.
func TestSearchChoosesATorrentItCanJoin(t *testing.T) {
	const name = "Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"
	for _, joins := range []bool{true, false} {
		f := seed(t, "http://src")
		follow(t, f, liveHash, "downloading", "pack", 700, f.slotID)
		s := withDownloads(&Searcher{Store: f.s})
		var asked []int64
		s.SharesTorrent = func(_ context.Context, ids []int64, hash string) bool {
			asked = ids
			return joins && hash == liveHash
		}
		vs := []mediafiles.Verdict{{Passed: true, Outcome: "passed", SlotIDs: []int64{7}}}
		s.refuseLive(context.Background(), []found{{src: domain.Source{ID: f.srcID}, item: Item{Title: name, InfoHash: liveHash, Protocol: "torrent"}}}, vs)
		if vs[0].Passed != joins || !slices.Equal(asked, []int64{7}) {
			t.Fatalf("joins %v: passed %v, asked for %v", joins, vs[0].Passed, asked)
		}
	}
}
