package sources

import (
	"context"
	"database/sql"
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func markSlotStalled(t *testing.T, s *database.Store, slotID int64) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = ? WHERE id = ?", mediafiles.SlotStalled, slotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// An automatic season search leaves stalled episodes alone so it does not
// re-pick the stalled torrent while waiting for Act after. A search started
// by hand still includes them.
func TestHandleSeason_SkipsStalledUnlessByHand(t *testing.T) {
	ts := &tvServer{answer: func(q url.Values) []string {
		return []string{
			"Copper.Valley.S01E01.1080p.WEB-DL.H.264-QUILL",
			"Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL",
			"Copper.Valley.S01E03.1080p.WEB-DL.H.264-QUILL",
		}
	}}
	f := seedShow(t, ts.start(t), nil)
	markSlotStalled(t, f.s, f.slots["S01E01"])
	var grabbed []int64
	sr := &Searcher{Store: f.s, OnChosen: func(_ context.Context, slotID, _ int64) { grabbed = append(grabbed, slotID) }}
	j := runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID})
	if j.State != "done" {
		t.Fatalf("automatic season search %s %+v", j.State, j.Error)
	}
	if st := f.state(t, "S01E01"); st != mediafiles.SlotStalled {
		t.Fatalf("automatic season search moved stalled S01E01 to %s", st)
	}
	for _, id := range grabbed {
		if id == f.slots["S01E01"] {
			t.Fatalf("automatic season search chose a Release for stalled S01E01")
		}
	}
	for _, ep := range []string{"S01E02", "S01E03"} {
		if st := f.state(t, ep); st != mediafiles.SlotChosen {
			t.Fatalf("wanted %s moved to %s, want chosen", ep, st)
		}
	}

	for _, ep := range []string{"S01E02", "S01E03"} {
		if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE slots SET state = ? WHERE id = ?", mediafiles.SlotWanted, f.slots[ep])
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	j = runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "by_hand": true})
	if j.State != "done" {
		t.Fatalf("manual season search %s %+v", j.State, j.Error)
	}
	if st := f.state(t, "S01E01"); st != mediafiles.SlotChosen {
		t.Fatalf("manual season search left stalled S01E01 in %s, want chosen", st)
	}
}

// An automatic episode search skips a stalled Slot; a manual search still runs.
func TestHandleSearchSlot_SkipsStalledUnlessByHand(t *testing.T) {
	ts := &tvServer{answer: func(url.Values) []string {
		return []string{"Copper.Valley.S01E01.1080p.WEB-DL.H.264-QUILL"}
	}}
	f := seedShow(t, ts.start(t), nil)
	markSlotStalled(t, f.s, f.slots["S01E01"])
	sr := &Searcher{Store: f.s}
	j := runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, map[string]any{"bulk": true})
	if j.Result["skipped"] == nil || len(ts.queries) != 0 {
		t.Fatalf("automatic search ran on stalled S01E01: result=%+v queries=%d", j.Result, len(ts.queries))
	}
	if st := f.state(t, "S01E01"); st != mediafiles.SlotStalled {
		t.Fatalf("automatic search moved stalled S01E01 to %s", st)
	}
	j = runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, map[string]any{"by_hand": true})
	if j.State != "done" || f.state(t, "S01E01") != mediafiles.SlotChosen {
		t.Fatalf("manual search %s %+v, slot %s", j.State, j.Result, f.state(t, "S01E01"))
	}
}

// An automatic album search leaves a stalled track alone; one started by hand
// still includes it.
func TestHandleAlbum_SkipsStalledUnlessByHand(t *testing.T) {
	for _, hand := range []bool{false, true} {
		ms := &musicServer{answer: func(url.Values) []string { return []string{flac} }}
		f := seedArtist(t, ms.start(t))
		markSlotStalled(t, f.s, f.slots["Low Tide Atlas 1-1"])
		want := mediafiles.SlotStalled
		params := map[string]any{}
		if hand {
			want, params = mediafiles.SlotChosen, map[string]any{"by_hand": true}
		}
		f.albumJob(t, &Searcher{Store: f.s}, lta, params)
		if st := f.state(t, "Low Tide Atlas 1-1"); st != want {
			t.Fatalf("by hand %v: stalled track is %s, want %s", hand, st, want)
		}
		if st := f.state(t, "Low Tide Atlas 1-2"); st != mediafiles.SlotChosen {
			t.Fatalf("by hand %v: wanted track is %s", hand, st)
		}
	}
}
