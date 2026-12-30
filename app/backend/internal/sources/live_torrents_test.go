package sources

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// follow writes a Download in state for the Slots, with the Release it came from.
func follow(t *testing.T, f fixture, hash, state, name string, size int64, slots ...int64) {
	t.Helper()
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		dr := &domain.Downloader{Name: "q", Adapter: "qbittorrent", Protocol: "torrent", URL: "http://q", Category: "c", PathMap: []domain.PathMap{}, AfterImport: "leave", State: "ok"}
		if _, err := database.Insert(tx, "downloaders", dr, domain.System); err != nil {
			return err
		}
		rel := &domain.Release{SourceID: f.srcID, Name: name, LinkRef: "http://src/old", Protocol: "torrent", Size: size, Flags: []string{}, Parsed: map[string]any{},
			MatchedSlotIDs: slots, Verdict: map[string]any{}, FoundBy: "auto_search", State: "chosen"}
		if _, err := database.Insert(tx, "releases", rel, domain.System); err != nil {
			return err
		}
		d := &domain.Download{DownloaderID: dr.ID, ReleaseID: &rel.ID, SlotIDs: slots, ExternalID: hash, State: state, FilesSeen: []domain.SeenFile{}, StartedBy: domain.System}
		if _, err := database.Insert(tx, "downloads", d, domain.System); err != nil {
			return err
		}
		for _, id := range slots {
			if _, err := tx.Exec("UPDATE slots SET state = 'stalled', active_download_id = ? WHERE id = ?", d.ID, id); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

const liveHash = "0123456789abcdef0123456789abcdef01234567"

func TestRefuseLive(t *testing.T) {
	const name = "Copper.Valley.S01E01.1080p.WEB-DL.H.264-QUILL"
	magnet := "magnet:?xt=urn:btih:" + liveHash
	for _, tc := range []struct {
		what, state string
		it          Item
		otherSource bool
		refused     bool
	}{
		{"same hash", "stalled", Item{Title: name, InfoHash: liveHash}, false, true},
		{"same hash, another Source and name", "downloading", Item{Title: "other", InfoHash: liveHash}, true, true},
		{"hash only in the magnet", "stalled", Item{Title: name, Link: magnet}, false, true},
		{"no hash, same Source, name and size", "stalled", Item{Title: name, Size: 700}, false, true},
		{"no hash, another size", "stalled", Item{Title: name, Size: 701}, false, false},
		{"no hash, another Source", "stalled", Item{Title: name, Size: 700}, true, false},
		{"another torrent of the same name", "stalled", Item{Title: name, Size: 700, InfoHash: "f" + liveHash[1:]}, false, false},
		{"the download failed", "failed", Item{Title: name, InfoHash: liveHash}, false, false},
		{"finished, a Slot still waits for it", "finished", Item{Title: name, InfoHash: liveHash}, false, true},
		{"imported", "finished", Item{Title: name, InfoHash: liveHash}, false, false},
		{"its Downloader is switched off", "stalled", Item{Title: name, InfoHash: liveHash}, false, false},
	} {
		t.Run(tc.what, func(t *testing.T) {
			f := seed(t, "http://src")
			follow(t, f, liveHash, tc.state, name, 700, f.slotID)
			exec := map[string]string{"imported": "UPDATE slots SET state = 'in_library'", "the download failed": "UPDATE slots SET state = 'failed'",
				"its Downloader is switched off": "UPDATE downloaders SET state = 'disabled'"}[tc.what]
			if exec != "" {
				if err := f.s.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(exec); return err }); err != nil {
					t.Fatal(err)
				}
			}
			tc.it.Protocol = "torrent"
			src := domain.Source{ID: f.srcID}
			if tc.otherSource {
				src.ID += 100
			}
			vs := []mediafiles.Verdict{{Passed: true, Outcome: "passed"}}
			withDownloads(&Searcher{Store: f.s}).refuseLive(context.Background(), []found{{src: src, item: tc.it}}, vs)
			if vs[0].Passed == tc.refused {
				t.Fatalf("passed %v, want refused %v: %+v", vs[0].Passed, tc.refused, vs[0].Reasons)
			}
		})
	}
}

// One season pack listed once per episode: while another episode downloads it,
// the search takes the next torrent. A listing without a hash is known by the
// hash an earlier send read from its file. Once the download is over, the same
// torrent may be picked again.
func TestSearchAfterASharedTorrentWasRefused(t *testing.T) {
	const same, other = "Copper.Valley.S01E02.1080p.WEB-DL.H.264-QUILL", "Copper.Valley.S01E02.720p.HDTV.x264-OXBOW"
	for _, tc := range []struct {
		what, state string
		found       []string
		want        string
	}{
		{"another torrent is next", "downloading", []string{same, other}, other},
		{"nothing else", "downloading", []string{same}, ""},
		{"the download is over", "finished", []string{same, other}, same},
	} {
		for _, recent := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, last results %v", tc.what, recent), func(t *testing.T) {
				ts := &tvServer{answer: func(url.Values) []string { return tc.found }}
				f := seedShow(t, ts.start(t), nil)
				follow(t, f.fixture, liveHash, tc.state, "Copper.Valley.S01E01.1080p.WEB-DL.H.264-QUILL", 1, f.slots["S01E01"])
				if tc.state == "finished" {
					exec(t, f.fixture, "UPDATE slots SET state = 'in_library' WHERE id = ?", f.slots["S01E01"])
				}
				id := f.slots["S01E02"]
				var sent []int64
				sr := withDownloads(&Searcher{Store: f.s, OnChosen: func(_ context.Context, _, rel int64) { sent = append(sent, rel) }})
				runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: id}, nil)
				if len(sent) != 1 || relByName(t, f.fixture, same).ID != sent[0] {
					t.Fatalf("first search sent %v, want the shared torrent", sent)
				}
				// The send was refused: the file named the hash, and the episode is wanted.
				if err := f.s.Write(context.Background(), func(tx *sql.Tx) error { return LearnInfoHashTx(tx, sent[0], liveHash) }); err != nil {
					t.Fatal(err)
				}
				exec(t, f.fixture, "UPDATE slots SET state = 'wanted', chosen_release_id = NULL WHERE id = ?", id)
				exec(t, f.fixture, "UPDATE releases SET state = 'passed_over' WHERE id = ?", sent[0])
				sent = nil
				params := map[string]any{}
				if recent {
					params[reuseParam] = true
				}
				// A second round must not start the same send over again.
				for range 2 {
					runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: id}, params)
				}
				got := ""
				if len(sent) > 0 {
					_ = f.s.Read().QueryRow("SELECT name FROM releases WHERE id = ?", sent[0]).Scan(&got)
				}
				if got != tc.want || len(sent) > 1 {
					t.Fatalf("sent %v %q, want %q", sent, got, tc.want)
				}
				if st := f.state(t, "S01E02"); tc.want == "" && st != mediafiles.SlotWanted {
					t.Fatalf("with nothing else the episode is %s, want wanted", st)
				}
			})
		}
	}
}

// A search by hand on a stalled episode takes the next best Release, never the
// torrent that is stalled. With nothing else the episode stays stalled.
func TestHandSearch_StalledTorrentFoundAgain(t *testing.T) {
	const dead, other = "Copper.Valley.S01E01.1080p.WEB-DL.H.264-QUILL", "Copper.Valley.S01E01.720p.HDTV.x264-OXBOW"
	for _, tc := range []struct {
		found []string
		want  mediafiles.SlotState
	}{
		{[]string{dead, other}, mediafiles.SlotChosen},
		{[]string{dead}, mediafiles.SlotStalled},
		{nil, mediafiles.SlotStalled},
	} {
		ts := &tvServer{answer: func(url.Values) []string { return tc.found }}
		f := seedShow(t, ts.start(t), nil)
		id := f.slots["S01E01"]
		// The first look learns the size the Source gives.
		sr := withDownloads(&Searcher{Store: f.s})
		j := runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: id}, map[string]any{"by_hand": true, "choose": false})
		if j.State != "done" {
			t.Fatalf("listing %s %+v", j.State, j.Error)
		}
		var size int64
		_ = f.s.Read().QueryRow("SELECT size FROM releases WHERE name = ?", dead).Scan(&size)
		follow(t, f.fixture, liveHash, "stalled", dead, size, id)
		var sent []int64
		sr.OnChosen = func(_ context.Context, _, rel int64) { sent = append(sent, rel) }
		if j = runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: id}, map[string]any{"by_hand": true}); j.State != "done" {
			t.Fatalf("search %s %+v", j.State, j.Error)
		}
		if st := f.state(t, "S01E01"); st != tc.want {
			t.Fatalf("found %v: episode is %s, want %s", tc.found, st, tc.want)
		}
		if tc.want == mediafiles.SlotChosen {
			var name string
			if len(sent) != 1 || f.s.Read().QueryRow("SELECT name FROM releases WHERE id = ?", sent[0]).Scan(&name) != nil || name != other {
				t.Fatalf("sent %v %q, want %s", sent, name, other)
			}
		} else if len(sent) != 0 {
			t.Fatalf("sent %v", sent)
		}
	}
}

// Movie, season and album searches by hand put a stalled Slot back too.
func TestHandSearch_EveryKindStaysStalled(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, time.Now().Add(-2*time.Hour), 50, liveHash)))
	m := seed(t, lf.url(t))
	follow(t, m, liveHash, "stalled", "x", 1, m.slotID)
	runKind(t, m, withDownloads(&Searcher{Store: m.s}), jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: m.slotID}, map[string]any{"by_hand": true})
	if sl := slotState(t, m); sl.State != mediafiles.SlotStalled {
		t.Fatalf("movie %s", sl.State)
	}
	if rel := relByName(t, m, web1080); !hasCode(rel, "hard.already_downloading") {
		t.Fatalf("the movie's stalled torrent was not refused: %v", reasonCodes(rel))
	}
	ts := &tvServer{answer: func(url.Values) []string { return nil }}
	f := seedShow(t, ts.start(t), nil)
	follow(t, f.fixture, liveHash, "stalled", "x", 1, f.slots["S01E01"])
	runKind(t, f.fixture, withDownloads(&Searcher{Store: f.s}), jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID, "by_hand": true})
	if a, b := f.state(t, "S01E01"), f.state(t, "S01E02"); a != mediafiles.SlotStalled || b != mediafiles.SlotWanted {
		t.Fatalf("season: stalled episode %s, wanted one %s", a, b)
	}
	ms := &musicServer{answer: func(url.Values) []string { return nil }}
	g := seedArtist(t, ms.start(t))
	follow(t, g.fixture, liveHash, "stalled", "x", 1, g.slots["Low Tide Atlas 1-1"])
	g.albumJob(t, withDownloads(&Searcher{Store: g.s}), lta, map[string]any{"by_hand": true})
	if a, b := g.state(t, "Low Tide Atlas 1-1"), g.state(t, "Low Tide Atlas 1-2"); a != mediafiles.SlotStalled || b != mediafiles.SlotWanted {
		t.Fatalf("album: stalled track %s, wanted one %s", a, b)
	}
}

// A stalled single does not push out the season pack that could replace it.
func TestHandSearch_StalledSingleLeavesThePack(t *testing.T) {
	const single, pack = "Copper.Valley.S01E01.1080p.WEB-DL.H.264-QUILL", "Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL"
	ts := &tvServer{answer: func(url.Values) []string { return []string{single, pack} }}
	f := seedShow(t, ts.start(t), nil)
	packWindowShow(t, f)
	sr := withDownloads(&Searcher{Store: f.s, PackReady: ready(true)})
	subject := &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, subject, map[string]any{"by_hand": true, "choose": false})
	follow(t, f.fixture, liveHash, "stalled", single, relByName(t, f.fixture, single).Size, subject.ID)
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, subject, map[string]any{"by_hand": true})
	if r := relByName(t, f.fixture, pack); r.State != "chosen" {
		t.Fatalf("pack %s %v", r.State, reasonCodes(r))
	}
}
