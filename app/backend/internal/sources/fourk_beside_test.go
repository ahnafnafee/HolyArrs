package sources

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const leftToOther = "is left to the other copy"

// fallbackRules puts Pick rules that take 1080p until a 4K release is out on
// the Version of the Slot and marks it as the title's 4K copy.
func fallbackRules(t *testing.T, f fixture, slotID int64, change func(*mediafiles.PickRulesBody)) {
	t.Helper()
	body := mediafiles.FourK()
	for i, s := range body.Steps {
		if s.Quality == "1080p_web" {
			body.Steps[i].Allowed = true
		}
	}
	if change != nil {
		change(&body)
	}
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		p := &mediafiles.PickRules{Name: "4K or 1080p", Kinds: []string{"movie", "show"}, Revision: 1, Body: body}
		if _, err := database.Insert(tx, "pick_rules", p, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE versions SET four_k = 1, pick_rules_id = ? WHERE id = (SELECT version_id FROM slots WHERE id = ?)", p.ID, slotID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func judgeNames(t *testing.T, f fixture, slotID int64, names ...string) []mediafiles.Verdict {
	t.Helper()
	sr := &Searcher{Store: f.s}
	c, err := sr.loadSlot(context.Background(), slotID)
	if err != nil {
		t.Fatal(err)
	}
	all := make([]found, len(names))
	for i, n := range names {
		all[i] = found{src: domain.Source{ID: f.srcID}, item: Item{Title: n, Protocol: "torrent"}}
	}
	_, vs, err := sr.judgeAll(context.Background(), c, all, true, false, false)
	if err != nil {
		t.Fatal(err)
	}
	return vs
}

const (
	movie1080 = "Dune.Part.Two.2024.1080p.WEB.H264-GROUP"
	movie2160 = "Dune.Part.Two.2024.2160p.WEB.HDR.H265-GROUP"
	movie720  = "Dune.Part.Two.2024.720p.WEB.H264-GROUP"
)

// The 4K copy of a movie takes its Pick rules' lower steps only while no other
// copy covers them, however either copy came to be there.
func TestFourKCopyLeavesLowerStepsToTheOtherCopy(t *testing.T) {
	const other = "(SELECT version_id FROM slots WHERE id = ?)"
	for name, tc := range map[string]struct {
		setup  func(t *testing.T, f fixture, otherSlot int64)
		refuse bool
	}{
		"the other copy is wanted": {nil, true},
		"the other copy was dropped": {func(t *testing.T, f fixture, o int64) {
			exec(t, f, "UPDATE slots SET keep_up_to_date = 0 WHERE id = ?", o)
		}, false},
		"the other copy is not kept up to date": {func(t *testing.T, f fixture, o int64) {
			exec(t, f, "UPDATE versions SET keep_up_to_date = 0 WHERE id = "+other, o)
		}, false},
		"the other copy is not kept up to date but has a file": {func(t *testing.T, f fixture, o int64) {
			exec(t, f, "UPDATE versions SET keep_up_to_date = 0 WHERE id = "+other, o)
			protectSlotCopy(t, f, o, slotVersion(t, f, o))
		}, true},
		"the other copy's file is gone from disk": {func(t *testing.T, f fixture, o int64) {
			exec(t, f, "UPDATE files SET state = 'missing' WHERE id = ?", protectSlotCopy(t, f, o, slotVersion(t, f, o)))
		}, false},
		"the other copy's rules stop at 720p": {func(t *testing.T, f fixture, o int64) {
			exec(t, f, `UPDATE pick_rules SET body = json_set(body, '$.steps', (SELECT json_group_array(json(CASE WHEN value ->> '$.quality' LIKE '1080p%'
				THEN json_set(value, '$.allowed', json('false')) ELSE value END)) FROM json_each(body, '$.steps')))
				WHERE id = (SELECT pick_rules_id FROM versions WHERE id = `+other+")", o)
		}, false},
		"the other copy is another edition": {func(t *testing.T, f fixture, o int64) {
			exec(t, f, "UPDATE versions SET edition = 'extended' WHERE id = "+other, o)
		}, false},
		"the other copy is an added dub": {func(t *testing.T, f fixture, o int64) {
			exec(t, f, `UPDATE versions SET audio_languages = '["de"]' WHERE id = `+other, o)
		}, false},
		"the main copy has its folder's audio language": {func(t *testing.T, f fixture, o int64) {
			exec(t, f, `UPDATE versions SET is_main = CASE WHEN id = `+other+` THEN 1 ELSE 0 END`, o)
			exec(t, f, `UPDATE versions SET audio_languages = '["de"]' WHERE id = `+other, o)
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			f := seed(t, "http://127.0.0.1:1/api")
			o := addMovieVersion(t, f, "Main HD")
			fallbackRules(t, f, f.slotID, nil)
			if tc.setup != nil {
				tc.setup(t, f, o)
			}
			vs := judgeNames(t, f, f.slotID, movie1080, movie2160, movie720)
			if vs[0].Passed == tc.refuse || verdictHas(vs[0], leftToOther) != tc.refuse {
				t.Errorf("1080p: passed=%v %+v", vs[0].Passed, vs[0].Reasons)
			}
			if !vs[1].Passed {
				t.Errorf("2160p refused: %+v", vs[1].Reasons)
			}
			// A step the rules never took keeps its own words.
			if vs[2].Passed || !verdictHas(vs[2], "not allowed in these Pick rules") {
				t.Errorf("720p: passed=%v %+v", vs[2].Passed, vs[2].Reasons)
			}
			// The other copy is judged as before.
			if vs := judgeNames(t, f, o, movie1080); verdictHas(vs[0], leftToOther) {
				t.Errorf("the other copy lost 1080p: %+v", vs[0].Reasons)
			}
		})
	}
}

func slotVersion(t *testing.T, f fixture, slotID int64) int64 {
	t.Helper()
	var id int64
	if err := f.s.Read().QueryRow("SELECT version_id FROM slots WHERE id = ?", slotID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestFourKOnlyMovieKeepsItsLowerSteps(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	fallbackRules(t, f, f.slotID, nil)
	if vs := judgeNames(t, f, f.slotID, movie1080); !vs[0].Passed {
		t.Fatalf("1080p refused for the only copy: %+v", vs[0].Reasons)
	}
}

// Rules with no 2160p step at all would leave the copy with nothing to take.
func TestFourKCopyOnRulesWithoutFourKTakesWhatTheyAllow(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	addMovieVersion(t, f, "Main HD")
	fallbackRules(t, f, f.slotID, func(b *mediafiles.PickRulesBody) {
		for i := range b.Steps {
			b.Steps[i].Allowed = b.Steps[i].Quality == "1080p_web"
		}
		b.GoodEnoughAt = "1080p_web"
	})
	if vs := judgeNames(t, f, f.slotID, movie1080); !vs[0].Passed {
		t.Fatalf("1080p refused: %+v", vs[0].Reasons)
	}
}

// The person's own Pick rules still judge the 4K release.
func TestFourKCopyBesideAnotherKeepsItsOwnRules(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	addMovieVersion(t, f, "Main HD")
	fallbackRules(t, f, f.slotID, func(b *mediafiles.PickRulesBody) { b.BlockedGroups = []string{"GROUP"} })
	vs := judgeNames(t, f, f.slotID, movie2160, "Dune.Part.Two.2024.2160p.WEB.HDR.H265-OTHER")
	if vs[0].Passed || !vs[1].Passed {
		t.Fatalf("own rules ignored: %+v / %+v", vs[0].Reasons, vs[1].Reasons)
	}
}

// addShowCopy gives the show a 1080p copy that wants only these episodes.
func addShowCopy(t *testing.T, f showFix, wants ...string) {
	t.Helper()
	v := mustVersion(t, f)
	v.ID, v.Label, v.FolderName, v.IsMain, v.FourK, v.KeepUpToDate = 0, "Main HD", "Copper Valley HD", false, false, false
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT id FROM pick_rules WHERE name = ?", mediafiles.GoodEverydayName).Scan(&v.PickRulesID); err != nil {
			return err
		}
		if _, err := database.Insert(tx, "versions", &v, domain.System); err != nil {
			return err
		}
		for label, item := range f.items {
			sl := &mediafiles.Slot{ItemID: item, VersionID: v.ID, State: mediafiles.SlotWanted}
			if slices.Contains(wants, label) {
				sl.KeepUpToDate = ptr(true)
			}
			if _, err := database.Insert(tx, "slots", sl, domain.System); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Each episode is looked at on its own: the other copy of the show may want
// only some of them.
func TestFourKShowLeavesOnlyTheOtherCopysEpisodes(t *testing.T) {
	f := seedShow(t, "http://127.0.0.1:1/api", nil)
	ctx := context.Background()
	fallbackRules(t, f.fixture, f.slots["S01E01"], nil)
	addShowCopy(t, f, "S01E01")
	sr := &Searcher{Store: f.s}
	judge := func(names ...string) []mediafiles.Verdict {
		t.Helper()
		set, err := sr.loadShow(ctx, mustTitle(t, f), mustVersion(t, f))
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range []string{"S01E01", "S01E02", "S01E03"} {
			set.target[f.slots[l]] = true
		}
		all := make([]found, len(names))
		for i, n := range names {
			all[i] = found{src: domain.Source{ID: f.srcID}, item: Item{Title: n, Size: 20 << 30, Protocol: "torrent", Published: time.Now().Add(-time.Hour)}}
		}
		_, vs, err := sr.judgeShow(ctx, set, all, false, false, sr.showRules(ctx))
		if err != nil {
			t.Fatal(err)
		}
		return vs
	}
	vs := judge("Copper.Valley.S01E01.1080p.WEB.H264-OXBOW", "Copper.Valley.S01E02.1080p.WEB.H264-OXBOW",
		"Copper.Valley.S01E01.2160p.WEB.HDR.H265-OXBOW", "Copper.Valley.S01.1080p.WEB.H264-OXBOW", "Copper.Valley.S01.2160p.WEB.HDR.H265-OXBOW")
	if vs[0].Passed || !verdictHas(vs[0], leftToOther) {
		t.Errorf("1080p of the episode the other copy wants: passed=%v %+v", vs[0].Passed, vs[0].Reasons)
	}
	if !vs[1].Passed || !vs[2].Passed || !vs[4].Passed {
		t.Errorf("refused: E02 1080p %+v / E01 2160p %+v / pack 2160p %+v", vs[1].Reasons, vs[2].Reasons, vs[4].Reasons)
	}
	if vs[3].Passed || !verdictHas(vs[3], "S01E01 1080p web "+leftToOther) {
		t.Errorf("1080p pack: passed=%v %+v", vs[3].Passed, vs[3].Reasons)
	}
	// With packs that gain only some episodes allowed, the pack is for the rest.
	setSetting(t, f.fixture, SettingPackUpgrade, "any")
	vs = judge("Copper.Valley.S01.1080p.WEB.H264-OXBOW")
	if want := []int64{f.slots["S01E02"], f.slots["S01E03"]}; !vs[0].Passed || !slices.Equal(vs[0].SlotIDs, want) {
		t.Errorf("1080p pack for the rest: passed=%v slots %v want %v %+v", vs[0].Passed, vs[0].SlotIDs, want, vs[0].Reasons)
	}
}

// A search of both copies gets one 1080p file, not two, and the 4K copy goes
// on waiting for its own.
func TestSearchTakesLowerStepOnceForBothCopies(t *testing.T) {
	const feed = `<?xml version="1.0"?><rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>
		<item><title>` + movie1080 + `</title><guid>1</guid><link>http://127.0.0.1/1.torrent</link><size>8000000000</size>
		<torznab:attr name="category" value="2000"/><torznab:attr name="seeders" value="50"/></item></channel></rss>`
	f := seed(t, feedServer(t, feed))
	o := addMovieVersion(t, f, "Main HD")
	fallbackRules(t, f, f.slotID, nil)
	sr := &Searcher{Store: f.s}
	runSearch(t, f, sr)
	state := func(id int64) (st string) {
		if err := f.s.Read().QueryRow("SELECT state FROM slots WHERE id = ?", id).Scan(&st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	if st := state(f.slotID); st != string(mediafiles.SlotWanted) {
		t.Errorf("4K copy is %s, want it still wanted", st)
	}
	f.slotID = o
	runSearch(t, f, sr)
	if st := state(o); st != string(mediafiles.SlotChosen) {
		t.Errorf("1080p copy is %s, want chosen", st)
	}
}

// A 1080p release that waited for the 4K copy is left to the other copy when that
// one came to want it during the wait.
func TestFourKCopyLetsGoOfHeldLowerStep(t *testing.T) {
	for name, tc := range map[string]struct {
		other bool
		want  mediafiles.SlotState
	}{
		"another copy wants it now": {true, mediafiles.SlotWanted},
		"still the only copy":       {false, mediafiles.SlotChosen},
	} {
		t.Run(name, func(t *testing.T) {
			lf := &liveFeed{}
			lf.set(feedOf(item(movie1080, time.Now(), 50, "")))
			f := seed(t, lf.url(t))
			o := addMovieVersion(t, f, "Main HD")
			exec(t, f, "UPDATE slots SET keep_up_to_date = 0 WHERE id = ?", o)
			fallbackRules(t, f, f.slotID, func(b *mediafiles.PickRulesBody) { b.Protocol.WaitMinutesTorrent = 100000 })
			sr := &Searcher{Store: f.s}
			runSearch(t, f, sr)
			if st := slotState(t, f).State; st != mediafiles.SlotHeld {
				t.Fatalf("before the wait ends: %s, want held", st)
			}
			if tc.other {
				exec(t, f, "UPDATE slots SET keep_up_to_date = NULL WHERE id = ?", o)
			}
			endWait(t, f)
			runKind(t, f, sr, jobs.KindGrabHeld, nil, nil)
			if st := slotState(t, f).State; st != tc.want {
				t.Errorf("after the wait: %s, want %s", st, tc.want)
			}
			if rel := relByName(t, f, movie1080); rel.State == "held" {
				t.Error("the release is still listed as waiting, for no copy")
			}
		})
	}
}

// The person can still pick a 1080p season pack for the 4K copy by hand.
func TestFourKCopyTakesLowerStepPackByHand(t *testing.T) {
	const name = "Copper.Valley.S01.1080p.WEB.H264-OXBOW"
	ts := &tvServer{answer: func(url.Values) []string { return []string{name} }}
	f := seedShow(t, ts.start(t), nil)
	fallbackRules(t, f.fixture, f.slots["S01E01"], nil)
	addShowCopy(t, f, "S01E01", "S01E02", "S01E03")
	sr := &Searcher{Store: f.s}
	runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "choose": false, "by_hand": true})
	pack := relByName(t, f.fixture, name)
	var nf *NeedsForceError
	if _, err := sr.Choose(context.Background(), pack.ID, 0, false, domain.System); !errors.As(err, &nf) || !strings.Contains(strings.Join(nf.Reasons, "; "), leftToOther) {
		t.Fatalf("without force: %v", err)
	}
	if ch, err := sr.Choose(context.Background(), pack.ID, 0, true, domain.System); err != nil || len(ch.SlotIDs) != 3 {
		t.Fatalf("with force: %+v %v", ch, err)
	}
}

// Both copies share one Release in a feed check. The 4K copy turning it down
// leaves the other copy waiting for it, also when both waited for it before.
func TestFourKCopyLeavesTheOtherCopysWaitAlone(t *testing.T) {
	for name, tc := range map[string]struct{ fourKLater, bothWaited bool }{
		"the 4K copy came first": {false, false},
		"the 4K copy came later": {true, false},
		"first, and both waited": {false, true},
		"later, and both waited": {true, true},
	} {
		t.Run(name, func(t *testing.T) {
			lf := &liveFeed{}
			lf.set(feedOf(item(movie1080, time.Now(), 50, "")))
			f := seed(t, lf.url(t))
			feedOn(t, f)
			fourK, other := f.slotID, addMovieVersion(t, f, "Second")
			if tc.fourKLater {
				fourK, other = other, fourK
			}
			fallbackRules(t, f, fourK, nil)
			waitMinutes(t, f, 100000)
			sr := &Searcher{Store: f.s}
			if tc.bothWaited {
				exec(t, f, "UPDATE versions SET four_k = 0")
				runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
				if a, b := heldOn(t, f, fourK), heldOn(t, f, other); a == 0 || a != b {
					t.Fatalf("the copies wait for %d and %d, want the same Release", a, b)
				}
				exec(t, f, "UPDATE versions SET four_k = 1 WHERE id = ?", slotVersion(t, f, fourK))
				lf.set(feedOf(item(movie720, time.Now(), 50, "")))
			}
			runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
			rel := relByName(t, f, movie1080)
			if rel.State != "held" || rel.HoldUntil == nil || RefusedByRules(rel) || heldOn(t, f, other) != rel.ID || heldOn(t, f, fourK) != 0 {
				t.Fatalf("after the feed check: release %s until %v, other copy waits for %d, 4K copy for %d", rel.State, rel.HoldUntil, heldOn(t, f, other), heldOn(t, f, fourK))
			}
			endWait(t, f)
			runKind(t, f, sr, jobs.KindGrabHeld, nil, nil)
			if a, b := stateOfSlot(t, f, other), stateOfSlot(t, f, fourK); a != mediafiles.SlotChosen || b != mediafiles.SlotWanted {
				t.Errorf("after the wait: other copy %s, 4K copy %s; want chosen and wanted", a, b)
			}
		})
	}
}

func stateOfSlot(t *testing.T, f fixture, slotID int64) mediafiles.SlotState {
	t.Helper()
	f.slotID = slotID
	return slotState(t, f).State
}

func TestFourKShowLeavesTheOtherCopysWaitAlone(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(heldPackItem("Copper.Valley.S01E01.1080p.WEB.H264-OXBOW")))
	f := seedShow(t, lf.url(t), nil)
	feedOn(t, f.fixture)
	addShowCopy(t, f, "S01E01")
	var fourK int64
	if err := f.s.Read().QueryRow("SELECT id FROM slots WHERE item_id = ? AND version_id <> ?", f.items["S01E01"], f.verID).Scan(&fourK); err != nil {
		t.Fatal(err)
	}
	fallbackRules(t, f.fixture, fourK, nil)
	waitMinutes(t, f.fixture, 100000)
	sr := &Searcher{Store: f.s}
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	endWait(t, f.fixture)
	runKind(t, f.fixture, sr, jobs.KindGrabHeld, nil, nil)
	if a, b := f.state(t, "S01E01"), stateOfSlot(t, f.fixture, fourK); a != mediafiles.SlotChosen || b != mediafiles.SlotWanted {
		t.Errorf("after the wait: other copy %s, 4K copy %s; want chosen and wanted", a, b)
	}
}

// Rules that also take cinema copies keep taking them on any title's only copy.
func TestCinemaCopyIsNotLeftToAnotherCopy(t *testing.T) {
	for _, fourK := range []int{0, 1} {
		f := seed(t, "http://127.0.0.1:1/api")
		fallbackRules(t, f, f.slotID, func(b *mediafiles.PickRulesBody) {
			for i := range b.Steps {
				b.Steps[i].Allowed = true
			}
			b.Never = nil
		})
		exec(t, f, "UPDATE versions SET four_k = ?", fourK)
		if vs := judgeNames(t, f, f.slotID, "Dune.Part.Two.2024.HDCAM.x264-GROUP"); verdictHas(vs[0], leftToOther) {
			t.Errorf("four_k=%d: %+v", fourK, vs[0].Reasons)
		}
	}
}

// With packs that gain only some episodes allowed, a hand pick of a 1080p pack
// goes to the same episodes the search would take it for.
func TestFourKCopyPackByHandLeavesTheOtherCopysEpisodes(t *testing.T) {
	const name = "Copper.Valley.S01.1080p.WEB.H264-OXBOW"
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(tvCaps))
			return
		}
		_, _ = w.Write([]byte(feedOf(strings.Replace(heldPackItem(name), `length="`, `length="2`, 1))))
	})
	f := seedShow(t, srv.URL+"/api", nil)
	setSetting(t, f.fixture, SettingPackUpgrade, "any")
	fallbackRules(t, f.fixture, f.slots["S01E01"], nil)
	addShowCopy(t, f, "S01E01")
	sr := &Searcher{Store: f.s}
	runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "choose": false, "by_hand": true})
	ch, err := sr.Choose(context.Background(), relByName(t, f.fixture, name).ID, 0, false, domain.System)
	if want := []int64{f.slots["S01E02"], f.slots["S01E03"]}; err != nil || !slices.Equal(ch.SlotIDs, want) {
		t.Fatalf("%+v %v, want Slots %v", ch, err, want)
	}
}

// A Release refused for one Slot of a copy frees every Slot of that copy, and
// leaves another copy's wait alone.
func TestFreeFailedHeldFreesTheWholeCopy(t *testing.T) {
	var feed string
	f, sr := heldPackShow(t, &feed)
	addShowCopy(t, f, "S01E01")
	var other int64
	if err := f.s.Read().QueryRow("SELECT id FROM slots WHERE item_id = ? AND version_id <> ?", f.items["S01E01"], f.verID).Scan(&other); err != nil {
		t.Fatal(err)
	}
	rel := heldOn(t, f.fixture, f.slots["S01E01"])
	exec(t, f.fixture, "UPDATE slots SET state = 'held', held_release_id = ? WHERE id = ?", rel, other)
	one := map[int64]int64{f.slots["S01E01"]: rel}
	if err := sr.freeFailedHeld(context.Background(), domain.System, one, []found{{relID: rel}}, []mediafiles.Verdict{{}}); err != nil {
		t.Fatal(err)
	}
	for _, ep := range heldPackEps {
		if st := f.state(t, ep); st != mediafiles.SlotWanted {
			t.Errorf("%s is %s, want wanted", ep, st)
		}
	}
	if heldOn(t, f.fixture, other) != rel {
		t.Error("the other copy lost its wait")
	}
}
