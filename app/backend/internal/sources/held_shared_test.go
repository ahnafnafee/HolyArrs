package sources

import (
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// One release can be waited on by several albums or copies, each judged alone.
// When one of them takes a better release, the others keep their wait and get it.

func TestSharedWait_OneAlbumTakesABetterRelease(t *testing.T) {
	for name, tc := range map[string]struct {
		better       string
		moves, stays []string
	}{
		"the first album moves on": {"Velvet Cartography - Low Tide Atlas (2019) [FLAC 24bit]|900", ltaTracks, hsTracks},
		"the last album moves on":  {"Velvet Cartography - Harbour Songs (2021) [FLAC 24bit]|300", hsTracks, ltaTracks},
	} {
		t.Run(name, func(t *testing.T) {
			var feed []string
			f, sr := waitingDiscography(t, &feed)
			old := relByName(t, f.fixture, discogName).ID
			feed = []string{tc.better}
			runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
			if a, b := heldOn(t, f.fixture, f.slots[tc.moves[0]]), heldOn(t, f.fixture, f.slots[tc.stays[0]]); a == old || a == 0 || b != old {
				t.Fatalf("the albums wait on %d and %d, want a new release and the discography %d", a, b, old)
			}
			if st := relByName(t, f.fixture, discogName).State; st != "held" {
				t.Errorf("the discography is %s, want held", st)
			}
			endWait(t, f.fixture)
			runKind(t, f.fixture, sr, jobs.KindGrabHeld, nil, nil)
			for _, l := range append(tc.moves[:len(tc.moves):len(tc.moves)], tc.stays...) {
				want := old
				if slices.Contains(tc.moves, l) {
					want = heldOrChosen(t, f.fixture, f.slots[tc.moves[0]])
				}
				if got := heldOrChosen(t, f.fixture, f.slots[l]); f.state(t, l) != mediafiles.SlotChosen || got != want {
					t.Errorf("%s after the wait: %s with release %d, want chosen with %d", l, f.state(t, l), got, want)
				}
			}
			if a := heldOrChosen(t, f.fixture, f.slots[tc.moves[0]]); a == old {
				t.Error("the album that moved on was given the discography")
			}
		})
	}
}

// When the last one waiting takes another release, nothing waits on the old
// one any more and it is passed over.
func TestSharedWait_PassedOverOnceNobodyWaits(t *testing.T) {
	var feed []string
	f, sr := waitingDiscography(t, &feed)
	feed = []string{"Velvet Cartography - Low Tide Atlas (2019) [FLAC 24bit]|900", "Velvet Cartography - Harbour Songs (2021) [FLAC 24bit]|300"}
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	f.wantTracks(t, "after the feed check", append(hsTracks[:2:2], ltaTracks...), mediafiles.SlotHeld)
	if rel := relByName(t, f.fixture, discogName); rel.State != "passed_over" || rel.HoldUntil != nil {
		t.Errorf("the discography is %s until %v, want passed over", rel.State, rel.HoldUntil)
	}
}

// A season pack is judged for its episodes together, and by default every one of
// them must gain. When a person picks another release for one, it is let go.
func TestSharedWait_SeasonPackLetGoWithOneEpisode(t *testing.T) {
	var feed string
	f, sr := heldPackShow(t, &feed)
	setSetting(t, f.fixture, SettingPackUpgrade, "all")
	const single = "Copper.Valley.S01E01.720p.WEB-DL.H.264-QUILL"
	feed = heldPackItem(single)
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	byHand := relByName(t, f.fixture, single).ID
	if _, err := sr.Choose(t.Context(), byHand, f.slots["S01E01"], true, domain.System); err != nil {
		t.Fatal(err)
	}
	endWait(t, f.fixture)
	runKind(t, f.fixture, sr, jobs.KindGrabHeld, nil, nil)
	if got := heldOrChosen(t, f.fixture, f.slots["S01E01"]); got != byHand {
		t.Errorf("S01E01 has release %d, want the one picked by hand %d", got, byHand)
	}
	for _, ep := range []string{"S01E02", "S01E03"} {
		if st := f.state(t, ep); st != mediafiles.SlotWanted {
			t.Errorf("%s after the wait: %s, want wanted", ep, st)
		}
	}
	if st := relByName(t, f.fixture, heldPack).State; st != "passed_over" {
		t.Errorf("the pack is %s, want passed over", st)
	}
}

func TestSharedWait_OneCopyOfAMovieTakesABetterRelease(t *testing.T) {
	only := func(steps ...string) func(*mediafiles.PickRulesBody) {
		return func(b *mediafiles.PickRulesBody) {
			for i := range b.Steps {
				b.Steps[i].Allowed = slices.Contains(steps, b.Steps[i].Quality)
			}
		}
	}
	lf := &liveFeed{}
	lf.set(feedOf(item(movie720, time.Now(), 50, "")))
	f := seed(t, lf.url(t))
	feedOn(t, f)
	hd, small := f.slotID, addMovieVersion(t, f, "Second")
	fallbackRules(t, f, hd, only("720p_web", "1080p_web"))
	exec(t, f, "UPDATE pick_rules SET name = 'up to 1080p' WHERE name = '4K or 1080p'")
	exec(t, f, "UPDATE versions SET four_k = 0")
	fallbackRules(t, f, small, only("720p_web"))
	exec(t, f, "UPDATE versions SET four_k = 0")
	waitMinutes(t, f, 100000)
	sr := &Searcher{Store: f.s}
	runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	shared := relByName(t, f, movie720).ID
	if a, b := heldOn(t, f, hd), heldOn(t, f, small); a != shared || b != shared {
		t.Fatalf("the copies wait on %d and %d, want both on %d", a, b, shared)
	}
	lf.set(feedOf(item(movie1080, time.Now(), 50, "")))
	runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	endWait(t, f)
	runKind(t, f, sr, jobs.KindGrabHeld, nil, nil)
	if a, b := heldOrChosen(t, f, hd), heldOrChosen(t, f, small); a != relByName(t, f, movie1080).ID || b != shared {
		t.Errorf("the copies got %d and %d, want the 1080p release and %d", a, b, shared)
	}
	if st := stateOfSlot(t, f, small); st != mediafiles.SlotChosen {
		t.Errorf("the 720p copy is %s, want chosen", st)
	}
}

// heldOrChosen is the Release a Slot waits on or was given, 0 for none.
func heldOrChosen(t *testing.T, f fixture, slotID int64) int64 {
	t.Helper()
	var id int64
	if err := f.s.Read().QueryRow("SELECT COALESCE(held_release_id, chosen_release_id, 0) FROM slots WHERE id = ?", slotID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
