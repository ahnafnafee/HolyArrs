package sources

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// rssLoser is a feed check in which a torrent beat a Release of an RSS
// Source, whose torrent then failed.
type rssLoser struct {
	f          fixture
	loser      string
	slots      []int64
	kind       string
	subject    *domain.Subject
	params     map[string]any
	rss        int64
	sr         *Searcher
	tor        *liveFeed
	loserFeeds *liveFeed
}

const (
	valleyWinner = "Copper.Valley.S01.1080p.BluRay.x264-GROUP"
	valleyLoser  = "Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL"
	albumLoser   = "Velvet Cartography - Low Tide Atlas (2019) [MP3 320]"
)

// loseFeedPick runs the feed check, fails the winner and empties both feeds:
// the search after it can only know the loser from what is stored.
func loseFeedPick(t *testing.T, kind string) rssLoser {
	t.Helper()
	x := rssLoser{tor: &liveFeed{}, loserFeeds: &liveFeed{}, params: map[string]any{}}
	pub := time.Now().Add(-time.Hour)
	winner, winMB, loseMB := br1080, 4096, 4096
	switch kind {
	case "movie":
		x.f, x.loser = seed(t, x.tor.url(t)), web1080
		x.slots = []int64{x.f.slotID}
		x.kind, x.subject = jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: x.f.slotID}
		x.params[reuseParam] = true
	case "show":
		f := seedShow(t, x.tor.url(t), nil)
		winner, x.loser, winMB, loseMB = valleyWinner, valleyLoser, 9000, 3600
		x.f, x.slots = f.fixture, []int64{f.slots["S01E01"], f.slots["S01E02"], f.slots["S01E03"]}
		x.kind, x.subject = jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}
		x.params["version_id"] = f.verID
	case "artist":
		f := seedArtist(t, x.tor.url(t))
		winner, x.loser, winMB, loseMB = flac, albumLoser, 300, 100
		x.f = f.fixture
		for _, l := range ltaTracks {
			x.slots = append(x.slots, f.slots[l])
		}
		x.kind, x.subject = jobs.KindSearchAlbum, &domain.Subject{Type: "part", ID: f.albums[lta]}
		x.params["version_id"] = f.verID
	}
	x.tor.set(feedOf(fmt.Sprintf(`<item><title>%s</title><pubDate>%s</pubDate><enclosure url="http://tor/1.torrent" length="%d" type="application/x-bittorrent"/><torznab:attr name="seeders" value="50"/></item>`,
		winner, pub.Format(time.RFC1123Z), int64(winMB)<<20)))
	x.loserFeeds.set(feedOf(fmt.Sprintf(`<item><title>%s</title><pubDate>%s</pubDate><enclosure url="http://nzb/get/1.nzb" length="%d" type="application/x-nzb"/></item>`,
		x.loser, pub.Format(time.RFC1123Z), int64(loseMB)<<20)))
	feedOn(t, x.f)
	x.rss = addSource(t, x.f.s, "Usenet RSS", x.loserFeeds.url(t), 25, "enabled")
	exec(t, x.f, `UPDATE sources SET format = 'rss', protocol = 'usenet', kinds = '[]', use_for = '{"feed":true}' WHERE id = ?`, x.rss)
	x.sr = &Searcher{Store: x.f.s}
	if j := runKind(t, x.f, x.sr, jobs.KindFeedCheck, nil, nil); j.State != "done" {
		t.Fatalf("feed job %s %v", j.State, j.Error)
	}
	win, lost := relByName(t, x.f, winner), relByName(t, x.f, x.loser)
	if win.State != "chosen" || lost.State != "passed_over" {
		t.Fatalf("winner %s, loser %s %v; want chosen and passed_over", win.State, lost.State, reasonCodes(lost))
	}
	if err := x.sr.TurnDown(context.Background(), win.ID, "the download failed: no files", domain.System); err != nil {
		t.Fatal(err)
	}
	for _, id := range x.slots {
		exec(t, x.f, "UPDATE slots SET state = 'failed', chosen_release_id = NULL WHERE id = ?", id)
	}
	x.tor.set(feedOf())
	x.loserFeeds.set(feedOf())
	return x
}

// search runs the search a failed Download queues and says whether the loser was picked for every Slot.
func (x rssLoser) search(t *testing.T) bool {
	t.Helper()
	if j := runKind(t, x.f, x.sr, x.kind, x.subject, x.params); j.State != "done" {
		t.Fatalf("search job %s %v", j.State, j.Error)
	}
	n := 0
	for _, id := range x.slots {
		var st, name string
		_ = x.f.s.Read().QueryRow("SELECT s.state, COALESCE(r.name, '') FROM slots s LEFT JOIN releases r ON r.id = s.chosen_release_id WHERE s.id = ?", id).Scan(&st, &name)
		if st == string(mediafiles.SlotChosen) && name == x.loser {
			n++
		}
	}
	if n != 0 && n != len(x.slots) {
		t.Fatalf("picked for %d of %d Slots", n, len(x.slots))
	}
	return n > 0
}

// An RSS Source cannot be searched, so the Release of it that lost a feed pick
// is taken from what is stored when the winner's Download fails.
func TestFeedLoser_PickedAfterTheWinnerFails(t *testing.T) {
	for _, kind := range []string{"movie", "show", "artist"} {
		t.Run(kind, func(t *testing.T) {
			if x := loseFeedPick(t, kind); !x.search(t) {
				t.Fatalf("%s was not picked: %s", x.loser, relByName(t, x.f, x.loser).State)
			}
		})
	}
}

// What the pick after a failure still leaves alone, and what does not stop it.
func TestFeedLoser_Limits(t *testing.T) {
	const byName = " WHERE found_by = 'feed' AND state = 'passed_over'"
	for _, tc := range []struct {
		name, sql string
		picked    bool
	}{
		{"its own download failed", `INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url, username, state, removed)
			VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'Lab', 'sabnzbd', 'usenet', 'http://127.0.0.1:9', '', 'ok', 0);
			INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, release_id, slot_ids, external_id, progress, state, started_by)
			SELECT created_at, created_by, updated_at, updated_by, (SELECT max(id) FROM downloaders), id, '[]', 'x', 0, 'failed', '{}' FROM releases` + byName, false},
		{"turned down by a person", "UPDATE releases SET state = 'turned_down', verdict = json_set(verdict, '$.turned_down_reason', 'turned down by hand')" + byName, false},
		{"turned down for this Slot", "UPDATE releases SET verdict = json_set(verdict, '$.turned_down_slot_ids', matched_slot_ids)" + byName, false},
		{"removed from Held by a person", "UPDATE releases SET verdict = json_set(verdict, '$.removed_by_hand', json('true'))" + byName, false},
		{"it was chosen but could not be sent", "UPDATE releases SET verdict = json_set(verdict, '$.by_slot', json_object(CAST(json_extract(matched_slot_ids, '$[0]') AS TEXT), json_object('outcome', 'chosen')))" + byName, false},
		{"its Source is off", "UPDATE sources SET state = 'disabled' WHERE format = 'rss'", false},
		{"its Source's monitoring is off", `UPDATE sources SET use_for = '{"feed":false}' WHERE format = 'rss'`, false},
		{"its Source's tag is not on the title", `UPDATE sources SET tags = '["kids"]' WHERE format = 'rss'`, false},
		{"another copy refused it", "UPDATE releases SET state = 'refused'" + byName, true},
		{"its folder asks only tagged Sources", `UPDATE sources SET tags = '["anime"]' WHERE format = 'rss';
			UPDATE library_folders SET new_title_tags = '["anime"]', only_tagged_sources = 1`, true},
		{"the other Sources are down", "UPDATE sources SET url = 'http://127.0.0.1:1/api' WHERE format != 'rss'", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := loseFeedPick(t, "movie")
			exec(t, x.f, tc.sql)
			_ = runKind(t, x.f, x.sr, x.kind, x.subject, x.params)
			if got := relByName(t, x.f, x.loser).State == "chosen"; got != tc.picked {
				t.Fatalf("picked %v, want %v", got, tc.picked)
			}
		})
	}
}

// The search after a failure may answer from the last search's results. A
// Release an RSS Source still has is weighed with them, not after them.
func TestFeedLoser_WeighedWithReusedResults(t *testing.T) {
	x := loseFeedPick(t, "movie")
	const other = "Dune.Part.Two.2024.1080p.BluRay.x264-SECOND"
	pub := time.Now().Add(-time.Hour)
	x.tor.set(feedOf(item(other, pub, 50, ""), item(tv720, pub, 50, "")))
	if x.search(t) || relByName(t, x.f, other).State != "chosen" {
		t.Fatalf("the better torrent was not picked first")
	}
	if err := x.sr.TurnDown(context.Background(), relByName(t, x.f, other).ID, "the download failed: no files", domain.System); err != nil {
		t.Fatal(err)
	}
	exec(t, x.f, "UPDATE slots SET state = 'failed', chosen_release_id = NULL WHERE id = ?", x.f.slotID)
	if !x.search(t) {
		t.Fatalf("picked %s over the better %s", tv720, x.loser)
	}
}

// A loser that is refused now does not hide that no Source answered, and it is
// weighed again by the next search.
func TestFeedLoser_RefusedForNow(t *testing.T) {
	x := loseFeedPick(t, "movie")
	var up string
	_ = x.f.s.Read().QueryRow("SELECT url FROM sources WHERE id = ?", x.f.srcID).Scan(&up)
	var rules string
	_ = x.f.s.Read().QueryRow("SELECT body FROM pick_rules WHERE id = (SELECT pick_rules_id FROM versions LIMIT 1)").Scan(&rules)
	exec(t, x.f, "UPDATE pick_rules SET body = json_set(body, '$.blocked_groups', json_array('QUILL'))")
	exec(t, x.f, "UPDATE sources SET url = 'http://127.0.0.1:1/api' WHERE id = ?", x.f.srcID)
	_ = runKind(t, x.f, x.sr, x.kind, x.subject, x.params)
	if st := slotState(t, x.f).State; st == mediafiles.SlotNeedsADecision || st == mediafiles.SlotChosen {
		t.Fatalf("Slot is %s though no Source answered", st)
	}
	exec(t, x.f, "UPDATE sources SET url = ?, state = 'enabled', paused_until = NULL WHERE id = ?", up, x.f.srcID)
	if x.search(t) {
		t.Fatal("picked a refused Release")
	}
	exec(t, x.f, "UPDATE pick_rules SET body = ?", rules)
	exec(t, x.f, "UPDATE slots SET state = 'failed' WHERE id = ?", x.f.slotID)
	if !x.search(t) {
		t.Fatal("not weighed again once nothing refuses it")
	}
}

// A season pack that was chosen for some of the episodes and could not be sent
// is not picked again through an episode it once lost.
func TestFeedLoser_PackNotSentForSome(t *testing.T) {
	x := loseFeedPick(t, "show")
	exec(t, x.f, `UPDATE releases SET verdict = json_set(verdict, '$.by_slot."' || ? || '".outcome', 'chosen') WHERE name = ?`, x.slots[1], x.loser)
	if x.search(t) {
		t.Fatal("picked again")
	}
}
