package sources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// fullSource gives the Source a limit of one pick an hour and uses it, ago.
func fullSource(t *testing.T, f fixture, ago time.Duration) {
	t.Helper()
	exec(t, f, `UPDATE sources SET limits = '{"grabs_per_window":1,"window_seconds":3600}' WHERE id = ?`, f.srcID)
	var relID int64
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		r := &domain.Release{SourceID: f.srcID, Name: "Other", LinkRef: "x", Protocol: "torrent", Flags: []string{}, Parsed: map[string]any{},
			MatchedSlotIDs: []int64{}, Verdict: map[string]any{}, FoundBy: "auto_search", State: "chosen"}
		_, err := database.Insert(tx, "releases", r, domain.System)
		relID = r.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	exec(t, f, "UPDATE releases SET updated_at = ? WHERE id = ?", database.FormatTime(time.Now().Add(-ago)), relID)
}

// wantHeldForLimit checks the Slot waits for web1080 until the used pick is an hour old, and says the limit is why.
func wantHeldForLimit(t *testing.T, f fixture, name string, ago time.Duration) {
	t.Helper()
	sl, rel := slotState(t, f), relByName(t, f, name)
	if sl.State != mediafiles.SlotHeld || rel.State != "held" || rel.HoldUntil == nil {
		t.Fatalf("slot %s, release %s until %v; want both held", sl.State, rel.State, rel.HoldUntil)
	}
	if want := time.Now().Add(time.Hour - ago); rel.HoldUntil.Sub(want).Abs() > time.Minute {
		t.Fatalf("held until %v, want about %v", rel.HoldUntil, want)
	}
	if sl.LastReason == nil || !strings.Contains(*sl.LastReason, "is at its pick limit") {
		t.Fatalf("slot reason %v does not name the limit", sl.LastReason)
	}
}

func TestPickLimit_SearchHoldsAndSaysWhy(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now().Add(-time.Hour), 10, "")))
	f := seed(t, lf.url(t))
	fullSource(t, f, 30*time.Minute)
	runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	wantHeldForLimit(t, f, web1080, 30*time.Minute)

	// The used pick leaves the window: the wait ends and the Release is sent.
	exec(t, f, "UPDATE releases SET updated_at = ? WHERE name = 'Other'", database.FormatTime(time.Now().Add(-2*time.Hour)))
	exec(t, f, "UPDATE slots SET next_try_at = ?", database.FormatTime(time.Now().Add(-time.Second)))
	sent := 0
	runKind(t, f, &Searcher{Store: f.s, OnChosen: func(context.Context, int64, int64) { sent++ }}, jobs.KindGrabHeld, nil, nil)
	if slotState(t, f).State != mediafiles.SlotChosen || sent != 1 {
		t.Fatalf("slot %s, sent %d", slotState(t, f).State, sent)
	}
}

func TestPickLimit_FeedHoldsInsteadOfPassingOver(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(tv720, time.Now(), 50, "")))
	f := seed(t, lf.url(t))
	feedOn(t, f)
	fullSource(t, f, 10*time.Minute)
	runKind(t, f, &Searcher{Store: f.s}, jobs.KindFeedCheck, nil, nil)
	wantHeldForLimit(t, f, tv720, 10*time.Minute)
}

// A delay that ends while the Source is full sends nothing and waits on.
func TestPickLimit_DelayedReleaseWaitsForRoom(t *testing.T) {
	f, rel := holdForFeed(t)
	fullSource(t, f, 20*time.Minute)
	sent := 0
	sr := &Searcher{Store: f.s, OnChosen: func(context.Context, int64, int64) { sent++ }}
	runKind(t, f, sr, jobs.KindGrabHeld, nil, nil)
	if sent != 0 {
		t.Fatalf("sent %d over the limit", sent)
	}
	wantHeldForLimit(t, f, rel.Name, 20*time.Minute)
	if due, _, err := sr.ProbeGrabHeld(context.Background(), time.Now()); err != nil || due {
		t.Fatalf("still due %v %v, so the job would run every minute", due, err)
	}
}

// Two picks settling at once can't both take the last one.
func TestPickLimit_TwoSettlesAtOnce(t *testing.T) {
	f := seedShow(t, "http://unused/api", nil)
	exec(t, f.fixture, `UPDATE sources SET limits = '{"grabs_per_window":1,"window_seconds":3600}'`)
	for i := range 5 {
		exec(t, f.fixture, "UPDATE releases SET state = 'passed_over' WHERE state = 'chosen'")
		exec(t, f.fixture, "UPDATE slots SET state = 'wanted'")
		ids := []int64{}
		if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
			for _, name := range []string{"R1", "R2"} {
				r := &domain.Release{SourceID: f.srcID, Name: name, LinkRef: "x", Protocol: "torrent", Flags: []string{}, Parsed: map[string]any{},
					MatchedSlotIDs: []int64{}, Verdict: map[string]any{}, FoundBy: "auto_search", State: "judged"}
				if _, err := database.Insert(tx, "releases", r, domain.System); err != nil {
					return err
				}
				ids = append(ids, r.ID)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		sr := &Searcher{Store: f.s}
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for k, slot := range []int64{f.slots["S01E01"], f.slots["S01E02"]} {
			wg.Go(func() { errs[k] = sr.settleChosen(context.Background(), slot, ids[k], "R", domain.System) })
		}
		wg.Wait()
		ok, full := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				ok++
			case sourceFull(err) != nil:
				full++
			}
		}
		if ok != 1 || full != 1 {
			t.Fatalf("try %d: %v", i, errs)
		}
	}
}

// A person's pick over the limit asks first, naming it.
func TestPickLimit_HandPickNeedsForce(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now().Add(-time.Hour), 10, "")))
	f := seed(t, lf.url(t))
	fullSource(t, f, time.Minute)
	runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"choose": false})
	rel := relByName(t, f, web1080)
	sr := &Searcher{Store: f.s}
	_, err := sr.Choose(context.Background(), rel.ID, f.slotID, false, domain.System)
	var ask *NeedsForceError
	if !errors.As(err, &ask) || len(ask.Reasons) != 1 || !strings.Contains(ask.Reasons[0], "is at its pick limit") || slotState(t, f).State == mediafiles.SlotChosen {
		t.Fatalf("over the limit without asking: %v", err)
	}
	if _, err := sr.Choose(context.Background(), rel.ID, f.slotID, true, domain.System); err != nil {
		t.Fatal(err)
	}
}

// Episodes past the limit that no other Release fills are held, not dropped.
func TestPickLimit_ShowPicksWaitForRoom(t *testing.T) {
	f := seed(t, (&liveFeed{}).url(t))
	src := domain.Source{Meta: domain.Meta{ID: f.srcID}, Name: "s", Limits: domain.SourceLimits{GrabsPerWindow: 1}}
	vs := []mediafiles.Verdict{{Passed: true, Rank: 1, SlotIDs: []int64{1}}, {Passed: true, Rank: 2, SlotIDs: []int64{2}}}
	picks := (&Searcher{Store: f.s}).pickShow(context.Background(), []found{{src: src}, {src: src}}, vs, time.Now())
	if len(picks) != 2 || picks[0].held || !picks[1].held || vs[1].HoldUntil == nil || limitWhy(vs[1]) == "" {
		t.Fatalf("picks %+v, second %q until %v", picks, vs[1].Outcome, vs[1].HoldUntil)
	}
}

// A send that failed gives its pick back; sending it again must find room.
func TestPickLimit_ResendWaitsForRoom(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(br1080, time.Now().Add(-time.Hour), 10, "")))
	f := seed(t, lf.url(t))
	sent := 0
	sr := &Searcher{Store: f.s}
	runKind(t, f, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	rel := relByName(t, f, br1080)
	sr.OnChosen = func(context.Context, int64, int64) { sent++ }
	exec(t, f, "UPDATE slots SET state = 'wanted', chosen_release_id = NULL, last_reason = 'not sent: the Downloader did not answer'")
	exec(t, f, "UPDATE releases SET state = 'passed_over' WHERE id = ?", rel.ID)
	fullSource(t, f, time.Minute)
	if err := sr.Resend(context.Background(), f.slotID, rel.ID, domain.System); !errors.Is(err, ErrHeldForRoom) || sent != 0 {
		t.Fatalf("sent %d over the limit: %v", sent, err)
	}
	wantHeldForLimit(t, f, br1080, time.Minute)
}

// The other copy of a movie taking the same Release adds no pick: both are chosen, and the Release never turns into a held one.
func TestPickLimit_SecondCopySharesThePick(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now().Add(-2*time.Hour), 50, "")))
	f := seed(t, lf.url(t))
	feedOn(t, f)
	exec(t, f, `UPDATE sources SET limits = '{"grabs_per_window":1,"window_seconds":3600}'`)
	exec(t, f, `INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, keep_up_to_date, is_main)
		SELECT created_at, created_by, updated_at, updated_by, title_id, '4K', pick_rules_id, library_folder_id, 'Dune 4K', 1, 0 FROM versions LIMIT 1`)
	exec(t, f, `INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state)
		SELECT created_at, created_by, updated_at, updated_by, item_id, (SELECT max(id) FROM versions), 'wanted' FROM slots LIMIT 1`)
	runKind(t, f, &Searcher{Store: f.s}, jobs.KindFeedCheck, nil, nil)
	var chosen int
	_ = f.s.Read().QueryRow("SELECT count(*) FROM slots WHERE state = 'chosen'").Scan(&chosen)
	if got := relByName(t, f, web1080); got.State != "chosen" || chosen != 2 {
		t.Fatalf("release %s, %d of 2 copies chosen", got.State, chosen)
	}
}

// holdForLimitNow searches with the Source full, so the movie waits for room.
func holdForLimitNow(t *testing.T) fixture {
	t.Helper()
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now().Add(-time.Hour), 10, "")))
	f := seed(t, lf.url(t))
	fullSource(t, f, 10*time.Minute)
	runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	wantHeldForLimit(t, f, web1080, 10*time.Minute)
	return f
}

// A limit raised or taken off frees the wait at once, not when the old window ends.
func TestPickLimit_RaisedLimitSendsAtOnce(t *testing.T) {
	f := holdForLimitNow(t)
	sr := &Searcher{Store: f.s}
	if due, _, err := sr.ProbeGrabHeld(context.Background(), time.Now()); err != nil || due {
		t.Fatalf("due while full: %v %v", due, err)
	}
	exec(t, f, `UPDATE sources SET limits = '{"grabs_per_window":5,"window_seconds":3600}'`)
	if due, _, err := sr.ProbeGrabHeld(context.Background(), time.Now()); err != nil || !due {
		t.Fatalf("room, but not due: %v", err)
	}
	runKind(t, f, sr, jobs.KindGrabHeld, nil, nil)
	if st := slotState(t, f).State; st != mediafiles.SlotChosen {
		t.Fatalf("slot %s", st)
	}
}

// A wait for one Source's limit keeps no other Source out: the missing search asks them all again.
func TestPickLimit_MissingSearchAsksTheOthers(t *testing.T) {
	for _, nothing := range []bool{false, true} {
		f := holdForLimitNow(t)
		other := &liveFeed{}
		name := "other has it"
		if nothing {
			name = "other has nothing"
			other.set(feedOf())
		} else {
			other.set(feedOf(item(tv720, time.Now().Add(-time.Hour), 10, "")))
		}
		free := addSource(t, f.s, "Other", other.url(t), 30, "enabled")
		j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchMissing, nil, nil)
		if n, _ := j.Result["queued"].(float64); n != 1 {
			t.Fatalf("%s: queued %v, want the waiting movie's search", name, j.Result)
		}
		if st := slotState(t, f).State; st == mediafiles.SlotHeld && !nothing {
			t.Fatalf("%s: still held, so its search would skip it", name)
		}
		runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
		if nothing {
			wantHeldForLimit(t, f, web1080, 10*time.Minute)
			continue
		}
		if got := relByName(t, f, tv720); slotState(t, f).State != mediafiles.SlotChosen || got.State != "chosen" || got.SourceID != free {
			t.Fatalf("%s: slot %s, its release %s", name, slotState(t, f).State, got.State)
		}
	}
}

// A Release waiting out a delay is not one that waits for a limit: the missing search leaves it.
func TestPickLimit_MissingSearchLeavesADelay(t *testing.T) {
	f, _ := holdForFeed(t)
	j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchMissing, nil, nil)
	if n, _ := j.Result["queued"].(float64); n != 0 || slotState(t, f).State != mediafiles.SlotHeld {
		t.Fatalf("queued %v, slot %s", j.Result, slotState(t, f).State)
	}
}

// Albums wait and are searched again the same way.
func TestPickLimit_AlbumIsSearchedAgain(t *testing.T) {
	ms := &musicServer{answer: func(url.Values) []string { return []string{flac} }}
	f := seedArtist(t, ms.start(t))
	fullSource(t, f.fixture, 10*time.Minute)
	f.albumJob(t, &Searcher{Store: f.s}, lta, nil)
	for _, l := range ltaTracks {
		if st := f.state(t, l); st != mediafiles.SlotHeld {
			t.Fatalf("%s is %s", l, st)
		}
	}
	// The night's share ends in the middle of the album: it is let go and searched as a whole all the same.
	part := missingSlot{id: f.slots[ltaTracks[0]], part: f.albums[lta], ver: f.verID, kind: "artist", held: true}
	list, err := (&Searcher{Store: f.s}).lookPastLimit(context.Background(), []missingSlot{part}, domain.System)
	if err != nil || len(list) != len(ltaTracks) {
		t.Fatalf("%d of %d tracks go to the search: %v", len(list), len(ltaTracks), err)
	}
	for _, l := range ltaTracks {
		if st := f.state(t, l); st != mediafiles.SlotWanted {
			t.Fatalf("%s is %s after its Release was let go", l, st)
		}
	}
	f.albumJob(t, &Searcher{Store: f.s}, lta, nil)
	runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchMissing, nil, nil)
	var n int
	_ = f.s.Read().QueryRow("SELECT count(*) FROM jobs WHERE kind = 'search_album' AND subject LIKE ? AND state IN ('queued', 'running', 'done') AND params LIKE '%bulk%'", fmt.Sprintf("%%%d%%", f.albums[lta])).Scan(&n)
	if n == 0 {
		t.Fatal("the album waiting for room is not searched again")
	}
}

// A delay not over yet is kept; the limit is read again when it ends.
func TestPickLimit_KeepsAnotherWait(t *testing.T) {
	now := time.Now()
	delay := now.Add(time.Hour)
	full := &sourceFullError{why: "full", until: now.Add(time.Minute)}
	v := mediafiles.Verdict{HoldUntil: &delay}
	holdForLimit(&v, full, now)
	if !v.HoldUntil.Equal(delay) || limitWhy(v) != "" || v.Outcome != "held" {
		t.Fatalf("a delay became %v %q", v.HoldUntil, limitWhy(v))
	}
	past := now.Add(-time.Hour)
	v = mediafiles.Verdict{HoldUntil: &past}
	holdForLimit(&v, full, now)
	if !v.HoldUntil.Equal(full.until) || limitWhy(v) == "" {
		t.Fatalf("a delay that is over gave %v %q", v.HoldUntil, limitWhy(v))
	}
}

// A stalled Release does not take an episode from one that only waits for room.
func TestPickLimit_WaitBeatsAStall(t *testing.T) {
	f := seed(t, (&liveFeed{}).url(t))
	fullSource(t, f, time.Minute)
	until := time.Now().Add(time.Hour)
	src := domain.Source{Meta: domain.Meta{ID: f.srcID}, Name: "s", Limits: domain.SourceLimits{GrabsPerWindow: 1}}
	vs := []mediafiles.Verdict{{Passed: true, Rank: 1, SlotIDs: []int64{1}},
		{Passed: true, Rank: 2, SlotIDs: []int64{1}, HoldUntil: &until, Reasons: []mediafiles.Reason{{Rule: "stalled"}}}}
	picks := (&Searcher{Store: f.s}).pickShow(context.Background(), []found{{src: src}, {src: domain.Source{Meta: domain.Meta{ID: 99}}}}, vs, time.Now())
	if len(picks) != 1 || picks[0].idx != 0 || !picks[0].held {
		t.Fatalf("picks %+v", picks)
	}
}

// Lists a person picks from say the limit before the click, whatever else the Release failed.
func TestPickLimit_ListsNameTheLimit(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	fullSource(t, f, time.Minute)
	given := []ReleaseView{{SourceID: f.srcID, State: "judged", Reasons: []Reason{{Code: "wait.source_limit", Effect: "hold", Text: "old"}, {Code: "step.not_allowed", Effect: "fail", Text: "cam"}}},
		{SourceID: f.srcID, State: "chosen"}, {SourceID: 999, State: "judged"}}
	got := limitViews(context.Background(), f.s.Read(), given, time.Now())
	if got[0].NeedsForce || len(got[0].Reasons) != 2 || got[0].Reasons[1].Effect != "fail" || !strings.Contains(got[0].Reasons[1].Text, "is at its pick limit: 1 of 1 in the last 1h") {
		t.Fatalf("%+v", got[0])
	}
	if len(got[1].Reasons) != 0 || len(got[2].Reasons) != 0 || len(given[0].Reasons) != 2 || given[0].Reasons[0].Text != "old" {
		t.Fatalf("changed more than it should: %+v given %+v", got, given)
	}
}

// Two people picking at once: the second is asked, since the limit is read again inside the write.
func TestPickLimit_HandPickReadsItAgain(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	id := addRelease(t, f, web1080, "judged")
	fullSource(t, f, time.Minute)
	for _, force := range []bool{false, true} {
		err := f.s.Write(context.Background(), func(tx *sql.Tx) error { return handRoomTx(context.Background(), tx, id, force) })
		var ask *NeedsForceError
		if errors.As(err, &ask) == force {
			t.Fatalf("force %v: %v", force, err)
		}
	}
}

// The feed looks again at a Release passed over only for the limit, and not at others passed over.
func TestPickLimit_FeedLooksAgain(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	limited, ranked := addRelease(t, f, "limited", "passed_over"), addRelease(t, f, "ranked", "passed_over")
	exec(t, f, "UPDATE releases SET found_by = 'feed'")
	exec(t, f, `UPDATE releases SET verdict = '{"reasons":[{"step":"rank","rule":"source_limit","effect":"rank"}]}' WHERE id = ?`, limited)
	exec(t, f, `UPDATE releases SET verdict = '{"reasons":[{"step":"rank","rule":"first","effect":"rank"}]}' WHERE id = ?`, ranked)
	got, err := releasesSeen(context.Background(), f.s.Read(), f.srcID, []Item{{Title: "limited"}, {Title: "ranked"}})
	if err != nil || got["limited"].seen || got["limited"].refused != limited || !got["ranked"].seen {
		t.Fatalf("%+v %v", got, err)
	}
}

// groupSender is a followed group with one Release and a Searcher that counts its sends.
func groupSender(t *testing.T) (f fixture, id int64, sr *Searcher, sent *int, fail *error) {
	t.Helper()
	f = seed(t, "http://127.0.0.1:1/api")
	exec(t, f, "INSERT INTO followed_groups (id, name, auto_download, created_at) VALUES (1, 'QUILL', 1, ?)", database.FormatTime(time.Now()))
	exec(t, f, "INSERT INTO group_releases (id, group_id, source_id, name, link_ref, protocol, seen_at) VALUES (7, 1, ?, 'x', 'magnet:?xt=urn:btih:a', 'torrent', ?)", f.srcID, database.FormatTime(time.Now()))
	sent, fail = new(int), new(error)
	sr = &Searcher{Store: f.s, SendOutside: func(context.Context, int64, string, string, string, string, domain.Source) (string, error) {
		*sent++
		return "q", *fail
	}}
	return f, 7, sr, sent, fail
}

// Over the limit a followed group's Release waits as a Job, so a restart keeps it, and it follows the group's switch.
func TestPickLimit_GroupWaitsAsAJob(t *testing.T) {
	f, id, sr, sent, _ := groupSender(t)
	fullSource(t, f, 10*time.Minute)
	sr.Queue = jobs.New(f.s, jobs.Options{Workers: 1})
	if err := sr.sendGroupAuto(context.Background(), id, domain.System); err != nil || *sent != 0 {
		t.Fatalf("sent %d: %v", *sent, err)
	}
	var after string
	if err := f.s.Read().QueryRow("SELECT run_after FROM jobs WHERE kind = 'send_group' AND state = 'queued'").Scan(&after); err != nil {
		t.Fatalf("no Job waits: %v", err)
	}
	if at, err := time.Parse(database.TimeLayout, after); err != nil || time.Until(at)-50*time.Minute > time.Minute || time.Until(at) < 49*time.Minute {
		t.Fatalf("waits until %s", after)
	}
	exec(t, f, "UPDATE releases SET updated_at = ?", database.FormatTime(time.Now().Add(-2*time.Hour)))
	exec(t, f, "UPDATE followed_groups SET auto_download = 0")
	runKind(t, f, sr, jobs.KindSendGroup, &domain.Subject{Type: "group_release", ID: id}, nil)
	if *sent != 0 {
		t.Fatal("sent after its group was switched off")
	}
	exec(t, f, "UPDATE followed_groups SET auto_download = 1")
	runKind(t, f, sr, jobs.KindSendGroup, &domain.Subject{Type: "group_release", ID: id}, nil)
	runKind(t, f, sr, jobs.KindSendGroup, &domain.Subject{Type: "group_release", ID: id}, nil)
	if *sent != 1 {
		t.Fatalf("with room: sent %d, want once", *sent)
	}
}

// By hand it asks first, is sent when forced, and a send that fails gives the pick back.
func TestPickLimit_GroupByHand(t *testing.T) {
	f, id, sr, sent, fail := groupSender(t)
	fullSource(t, f, time.Minute)
	ctx := context.Background()
	if _, err := sr.SendGroupRelease(ctx, id, 0, false); sourceFull(err) == nil || *sent != 0 {
		t.Fatalf("sent %d without asking: %v", *sent, err)
	}
	*fail = errors.New("the Downloader is down")
	if _, err := sr.SendGroupRelease(ctx, id, 0, true); err == nil {
		t.Fatal("a failed send said nothing")
	}
	picks := func() int {
		n, err := picksSince(ctx, f.s.Read(), f.srcID, database.FormatTime(time.Now().Add(-time.Hour)))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if picks() != 1 {
		t.Fatalf("%d picks after a failed send, want the one before", picks())
	}
	*fail = nil
	if _, err := sr.SendGroupRelease(ctx, id, 0, true); err != nil || picks() != 2 {
		t.Fatalf("%d picks: %v", picks(), err)
	}
}

// Two followed group Releases sent at once can't both take the last pick.
func TestPickLimit_TwoGroupSendsAtOnce(t *testing.T) {
	f, id, sr, _, _ := groupSender(t)
	exec(t, f, `UPDATE sources SET limits = '{"grabs_per_window":1,"window_seconds":3600}'`)
	exec(t, f, "INSERT INTO group_releases (id, group_id, source_id, name, link_ref, protocol, seen_at) SELECT 8, group_id, source_id, 'y', link_ref, protocol, seen_at FROM group_releases")
	var sent atomic.Int32
	sr.SendOutside = func(context.Context, int64, string, string, string, string, domain.Source) (string, error) {
		sent.Add(1)
		time.Sleep(20 * time.Millisecond)
		return "q", nil
	}
	var wg sync.WaitGroup
	for _, x := range []int64{id, 8} {
		wg.Go(func() { _, _ = sr.SendGroupRelease(context.Background(), x, 0, false) })
	}
	wg.Wait()
	if sent.Load() != 1 {
		t.Fatalf("sent %d with one pick left", sent.Load())
	}
}

// A full main Source still lets the season search ask a kept-back one.
func TestPickLimit_OnlyWaitingAsksKeptBack(t *testing.T) {
	waits := mediafiles.Verdict{Reasons: []mediafiles.Reason{{Rule: limitRule, Effect: "hold", Detail: "full"}}}
	if !onlyWaiting(nil, nil) || !onlyWaiting([]showPick{{idx: 0}}, []mediafiles.Verdict{waits}) || onlyWaiting([]showPick{{idx: 0}, {idx: 1}}, []mediafiles.Verdict{waits, {}}) {
		t.Fatal("onlyWaiting")
	}
}

// The limit is one reason among others: the first click brings them all back, so nothing is replaced unasked.
func TestPickLimit_AsksEverythingAtOnce(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	id := addRelease(t, f, web1080, "turned_down")
	fullSource(t, f, time.Minute)
	_, err := (&Searcher{Store: f.s}).Choose(context.Background(), id, f.slotID, false, domain.System)
	var ask *NeedsForceError
	if !errors.As(err, &ask) || len(ask.Reasons) != 2 || !strings.Contains(ask.Reasons[0], "turned down") || !strings.Contains(ask.Reasons[1], "is at its pick limit") {
		t.Fatalf("asked %v", err)
	}
}

// showReleases stores two judged Releases of the show's Source.
func showReleases(t *testing.T, f showFix) (ids []int64) {
	t.Helper()
	for _, name := range []string{"R1", "R2"} {
		ids = append(ids, addRelease(t, f.fixture, name, "judged"))
	}
	return ids
}

// A pack that lost an episode to another search is replaced by the next Release; when that one waits for room, its wait has an end.
func TestPickLimit_SecondRoundWaitEnds(t *testing.T) {
	f := seedShow(t, "http://unused/api", nil)
	fullSource(t, f.fixture, 10*time.Minute)
	ids := showReleases(t, f)
	e1, e2 := f.slots["S01E01"], f.slots["S01E02"]
	exec(t, f.fixture, "UPDATE slots SET state = 'chosen' WHERE id = ?", e1)
	full := domain.Source{Meta: domain.Meta{ID: f.srcID}, Name: "s", Limits: domain.SourceLimits{GrabsPerWindow: 1, WindowSeconds: 3600}}
	all := []found{{src: domain.Source{Meta: domain.Meta{ID: 99}}, item: Item{Title: "R1"}}, {src: full, item: Item{Title: "R2"}}}
	vs := []mediafiles.Verdict{{Passed: true, Rank: 1, SlotIDs: []int64{e1, e2}}, {Passed: true, Rank: 2, SlotIDs: []int64{e2}}}
	sr := &Searcher{Store: f.s}
	_, held, _, _ := sr.settlePicks(context.Background(), domain.System, nil, f.titleID, nil, all, vs, ids, []showPick{{idx: 0, slots: []int64{e1, e2}}}, "Search", "", nil)
	var sl mediafiles.Slot
	if err := database.Get(context.Background(), f.s.Read(), "slots", e2, &sl); err != nil {
		t.Fatal(err)
	}
	if held != 1 || !mediafiles.WaitsForLimit(sl) || time.Until(*sl.NextTryAt) > time.Hour {
		t.Fatalf("held %d, slot %s until %v because %v", held, sl.State, sl.NextTryAt, sl.LastReason)
	}
}

// A pack whose send failed waits for room as a whole.
func TestPickLimit_ResentPackWaitsTogether(t *testing.T) {
	f := seedShow(t, "http://unused/api", nil)
	fullSource(t, f.fixture, 10*time.Minute)
	id := showReleases(t, f)[0]
	e1, e2 := f.slots["S01E01"], f.slots["S01E02"]
	exec(t, f.fixture, "UPDATE releases SET state = 'passed_over', verdict = json_object('pick_slot_ids', json_array(?, ?)) WHERE id = ?", e1, e2, id)
	exec(t, f.fixture, "UPDATE slots SET state = 'wanted', last_reason = 'not sent: down' WHERE id IN (?, ?)", e1, e2)
	if err := (&Searcher{Store: f.s}).Resend(context.Background(), e1, id, domain.System); !errors.Is(err, ErrHeldForRoom) {
		t.Fatal(err)
	}
	if a, b := f.state(t, "S01E01"), f.state(t, "S01E02"); a != mediafiles.SlotHeld || b != mediafiles.SlotHeld {
		t.Fatalf("episodes %s and %s, want both held", a, b)
	}
}

// A Release only the feed can find is not lost when the missing search lets it go: the Slot's search takes it back.
func TestPickLimit_FeedOnlyReleaseComesBack(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now(), 50, "")))
	f := seed(t, lf.url(t))
	feedOn(t, f)
	fullSource(t, f, 10*time.Minute)
	runKind(t, f, &Searcher{Store: f.s}, jobs.KindFeedCheck, nil, nil)
	wantHeldForLimit(t, f, web1080, 10*time.Minute)
	exec(t, f, "UPDATE sources SET format = 'rss'")
	sr := &Searcher{Store: f.s}
	if list, err := sr.lookPastLimit(context.Background(), []missingSlot{{id: f.slotID, kind: "movie", held: true}}, domain.System); err != nil || len(list) != 1 {
		t.Fatalf("%v %v", list, err)
	}
	c, err := sr.loadSlot(context.Background(), f.slotID)
	if err != nil {
		t.Fatal(err)
	}
	back, err := sr.feedLosers(context.Background(), c.ti, c.ver.ID, []int64{f.slotID}, askFirst, nil)
	if err != nil || len(back) != 1 || back[0].item.Title != web1080 {
		t.Fatalf("back %v %v", back, err)
	}
}

// Taken off the Held list by a person, it stays off.
func TestPickLimit_RemovedByHandStaysRemoved(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now(), 50, "")))
	f := seed(t, lf.url(t))
	feedOn(t, f)
	fullSource(t, f, 10*time.Minute)
	sr := &Searcher{Store: f.s}
	runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	exec(t, f, "UPDATE releases SET state = 'passed_over', verdict = json_set(verdict, '$.removed_by_hand', json('true')) WHERE name = ?", web1080)
	exec(t, f, "UPDATE slots SET state = 'wanted', held_release_id = NULL, next_try_at = NULL")
	runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	if st := slotState(t, f).State; st != mediafiles.SlotWanted {
		t.Fatalf("it came back: %s", st)
	}
}

// Room at the Source ends the waits for its limit, never the delay another copy gives the same Release.
func TestPickLimit_RoomLeavesTheOtherCopysDelay(t *testing.T) {
	f := holdForLimitNow(t)
	exec(t, f, `INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, keep_up_to_date, is_main)
		SELECT created_at, created_by, updated_at, updated_by, title_id, '4K', pick_rules_id, library_folder_id, 'Dune 4K', 1, 0 FROM versions LIMIT 1`)
	exec(t, f, `INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state, held_release_id, next_try_at, last_reason)
		SELECT created_at, created_by, updated_at, updated_by, item_id, (SELECT max(id) FROM versions), 'held', held_release_id, ?, 'holding it' FROM slots`, database.FormatTime(time.Now().Add(48*time.Hour)))
	exec(t, f, "UPDATE sources SET limits = '{}'")
	got, err := (&Searcher{Store: f.s}).limitHoldsWithRoom(context.Background(), time.Now())
	if err != nil || len(got) != 1 || got[0].ID != f.slotID {
		t.Fatalf("%v %v", got, err)
	}
}

// A better Release that waits for room is not given up for a worse one that can't be sent sooner; one that is sooner still wins.
func TestPickLimit_WaitBeatsALongerWait(t *testing.T) {
	f := seed(t, (&liveFeed{}).url(t))
	fullSource(t, f, 10*time.Minute) // room in 50 minutes
	full := found{src: domain.Source{Meta: domain.Meta{ID: f.srcID}, Name: "s", Limits: domain.SourceLimits{GrabsPerWindow: 1, WindowSeconds: 3600}}}
	free := found{src: domain.Source{Meta: domain.Meta{ID: 99}}}
	now := time.Now()
	long, short := now.Add(48*time.Hour), now.Add(5*time.Minute)
	for _, c := range []struct {
		name  string
		worse mediafiles.Verdict
		want  int
	}{
		{"a longer delay", mediafiles.Verdict{HoldUntil: &long}, 0},
		{"a release policy", mediafiles.Verdict{PolicyHold: true}, 0},
		{"a shorter delay", mediafiles.Verdict{HoldUntil: &short}, 1},
		{"no wait", mediafiles.Verdict{}, 1},
	} {
		verdicts := func() []mediafiles.Verdict {
			w := c.worse
			w.Passed, w.Rank, w.SlotIDs = true, 2, []int64{1}
			return []mediafiles.Verdict{{Passed: true, Rank: 1, SlotIDs: []int64{1}}, w}
		}
		sr := &Searcher{Store: f.s}
		if got := sr.pickWinner(context.Background(), []found{full, free}, verdicts(), now); got != c.want {
			t.Errorf("%s, movie: picked %d, want %d", c.name, got, c.want)
		}
		if got := sr.pickShow(context.Background(), []found{full, free}, verdicts(), now); len(got) != 1 || got[0].idx != c.want {
			t.Errorf("%s, show: picked %+v, want %d", c.name, got, c.want)
		}
	}
}

// A waiting pack that loses an episode to another indexer lets the others go at once; they do not wait on it for nothing.
func TestPickLimit_PackThatLostAnEpisode(t *testing.T) {
	f := seedShow(t, "http://unused/api", nil)
	id := addRelease(t, f.fixture, "pack", "held")
	e1, e2 := f.slots["S01E01"], f.slots["S01E02"]
	exec(t, f.fixture, "UPDATE slots SET state = 'held', held_release_id = ?, next_try_at = '2999-01-01T00:00:00Z' WHERE id IN (?, ?)", id, e1, e2)
	lost := mediafiles.Verdict{Passed: true, Outcome: "passed_over", Reasons: []mediafiles.Reason{{Rule: limitRule, Effect: "rank"}}}
	if err := (&Searcher{Store: f.s}).freeFailedHeld(context.Background(), domain.System, map[int64]int64{e1: id, e2: id}, []found{{relID: id}}, []mediafiles.Verdict{lost}); err != nil {
		t.Fatal(err)
	}
	if a, b := f.state(t, "S01E01"), f.state(t, "S01E02"); a != mediafiles.SlotWanted || b != mediafiles.SlotWanted {
		t.Fatalf("episodes %s and %s, want both looking", a, b)
	}
}

// History names the limit for an ordinary search too.
func TestPickLimit_HistoryNamesIt(t *testing.T) {
	f := holdForLimitNow(t)
	evs, _, err := f.s.Events(context.Background(), database.EventFilter{Limit: 5, Kinds: []string{EventReleaseHeld}})
	if err != nil || len(evs) != 1 || !strings.Contains(fmt.Sprint(evs[0].Data["reason"]), "is at its pick limit") {
		t.Fatalf("%v %v", evs, err)
	}
}

// ownDownload points the Slot at a Download of its own.
func ownDownload(t *testing.T, f fixture, slotID int64, state string) (id int64) {
	t.Helper()
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		d := &domain.Downloader{Name: "q", Adapter: "qbittorrent", Protocol: "torrent", URL: "http://q", Category: "c", PathMap: []domain.PathMap{}, AfterImport: "leave", State: "ok"}
		if _, err := database.Insert(tx, "downloaders", d, domain.System); err != nil {
			return err
		}
		dl := &domain.Download{DownloaderID: d.ID, SlotIDs: []int64{slotID}, ExternalID: "e", State: state, FilesSeen: []domain.SeenFile{}, StartedBy: domain.System}
		var err error
		id, err = database.Insert(tx, "downloads", dl, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	exec(t, f, "UPDATE slots SET active_download_id = ? WHERE id = ?", id, slotID)
	return id
}

// A search from a decision card, or for a stalled download, that finds only a Release over the limit puts the Slot back:
// waiting would hide its own Download, whose files the clean-up could then remove. One whose Download is over does wait.
func TestPickLimit_NeverHidesTheSlotsOwnDownload(t *testing.T) {
	for _, c := range []struct {
		from     mediafiles.SlotState
		download string
		want     mediafiles.SlotState
	}{
		{mediafiles.SlotNeedsADecision, "finished", mediafiles.SlotNeedsADecision},
		{mediafiles.SlotStalled, "stalled", mediafiles.SlotStalled},
		{mediafiles.SlotFailed, "failed", mediafiles.SlotHeld},
		{mediafiles.SlotFailed, "cleaned", mediafiles.SlotHeld}, // removed by a person, who asked to search again
	} {
		lf := &liveFeed{}
		lf.set(feedOf(item(web1080, time.Now().Add(-time.Hour), 10, "")))
		f := seed(t, lf.url(t))
		fullSource(t, f, time.Minute)
		ownDownload(t, f, f.slotID, c.download)
		exec(t, f, "UPDATE slots SET state = ?", string(c.from))
		sr := &Searcher{Store: f.s, NoDownloadWaited: noDownloadWaited, DownloadLive: func(context.Context, int64) bool { return c.download == "stalled" }}
		runKind(t, f, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"by_hand": true})
		sl := slotState(t, f)
		if sl.State != c.want || (sl.ActiveDownloadID == nil) != (c.want == mediafiles.SlotHeld) || sl.LastReason == nil || !strings.Contains(*sl.LastReason, mediafiles.LimitWords) {
			t.Errorf("from %s: now %s because %v, want %s and the limit named", c.from, sl.State, sl.LastReason, c.want)
		}
	}
}

// The same for a season: its stalled episode goes back to stalled, the other one waits.
func TestPickLimit_SeasonKeepsAStalledEpisode(t *testing.T) {
	ts := &tvServer{answer: func(url.Values) []string {
		return []string{"Copper.Valley.S01E01.1080p.WEB-DL.H.264-QUILL", "Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"}
	}}
	f := seedShow(t, ts.start(t), nil)
	fullSource(t, f.fixture, time.Minute)
	ownDownload(t, f.fixture, f.slots["S01E01"], "stalled")
	exec(t, f.fixture, "UPDATE slots SET state = 'stalled' WHERE id = ?", f.slots["S01E01"])
	sr := &Searcher{Store: f.s, NoDownloadWaited: noDownloadWaited, DownloadLive: func(context.Context, int64) bool { return true }}
	runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "by_hand": true})
	if a, b := f.state(t, "S01E01"), f.state(t, "S01E02"); a != mediafiles.SlotStalled || b != mediafiles.SlotHeld {
		t.Fatalf("stalled episode %s, the other %s", a, b)
	}
}

// With Sources off a followed group's wait goes on.
func TestPickLimit_GroupWaitOutlastsSourcesOff(t *testing.T) {
	f, id, sr, sent, _ := groupSender(t)
	sr.SourcesOn = func() bool { return false }
	runKind(t, f, sr, jobs.KindSendGroup, &domain.Subject{Type: "group_release", ID: id}, nil)
	var n int
	_ = f.s.Read().QueryRow("SELECT count(*) FROM jobs WHERE kind = 'send_group' AND state = 'queued'").Scan(&n)
	if *sent != 0 || n != 1 {
		t.Fatalf("sent %d, %d still waiting", *sent, n)
	}
}

// The feed may hold a Slot again before the search it was let go for has run: that search asks the other indexers all the same.
func TestPickLimit_QueuedSearchRunsThoughHeldAgain(t *testing.T) {
	f := holdForLimitNow(t)
	other := &liveFeed{}
	other.set(feedOf(item(tv720, time.Now().Add(-time.Hour), 10, "")))
	addSource(t, f.s, "Other", other.url(t), 30, "enabled")
	runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"bulk": true})
	if got := relByName(t, f, tv720); got.State != "chosen" || slotState(t, f).State != mediafiles.SlotChosen {
		t.Fatalf("slot %s, the other indexer's release %s", slotState(t, f).State, got.State)
	}
}

// Search on a season or album that waits for one indexer's limit asks the others, by hand and for a queued search; with no room anywhere it waits again. Room at the same indexer stands for another one that has it.
func TestPickLimit_SeasonAndAlbumSearchWhileWaiting(t *testing.T) {
	for _, hand := range []bool{true, false} {
		for _, otherHas := range []bool{true, false} {
			want := mediafiles.SlotHeld
			if otherHas {
				want = mediafiles.SlotChosen
			}
			params := map[string]any{"by_hand": hand, "bulk": !hand}

			eps := []string{"Copper.Valley.S01E01.1080p.WEB-DL.H.264-QUILL", "Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL"}
			f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return eps }}).start(t), nil)
			fullSource(t, f.fixture, time.Minute)
			params["version_id"] = f.verID
			season := func() {
				runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, params)
			}
			season()
			if st := f.state(t, "S01E01"); st != mediafiles.SlotHeld {
				t.Fatalf("episode %s, want it waiting", st)
			}
			if otherHas {
				exec(t, f.fixture, "UPDATE sources SET limits = '{}'") // stands for another indexer with room
			}
			season()
			if a, b := f.state(t, "S01E01"), f.state(t, "S01E02"); a != want || b != want {
				t.Errorf("by hand %v, other has it %v: episodes %s and %s, want %s", hand, otherHas, a, b, want)
			}

			g := seedArtist(t, (&musicServer{answer: func(url.Values) []string { return []string{flac} }}).start(t))
			fullSource(t, g.fixture, time.Minute)
			delete(params, "version_id")
			g.albumJob(t, &Searcher{Store: g.s}, lta, params)
			if st := g.state(t, ltaTracks[0]); st != mediafiles.SlotHeld {
				t.Fatalf("track %s, want it waiting", st)
			}
			if otherHas {
				exec(t, g.fixture, "UPDATE sources SET limits = '{}'")
			}
			g.albumJob(t, &Searcher{Store: g.s}, lta, params)
			for _, l := range ltaTracks {
				if st := g.state(t, l); st != want {
					t.Errorf("by hand %v, other has it %v: %s is %s, want %s", hand, otherHas, l, st, want)
				}
			}
		}
	}
}
