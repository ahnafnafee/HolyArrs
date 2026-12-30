package sources

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// nzbItem is one Release as a Usenet site's RSS feed lists it: no seeders.
func nzbItem(name string, pub time.Time) string {
	return fmt.Sprintf(`<item><title>%s</title><pubDate>%s</pubDate><enclosure url="http://nzb/get/%s.nzb" length="4294967296" type="application/x-nzb"/></item>`,
		name, pub.Format(time.RFC1123Z), strings.ToLower(name))
}

// A Usenet RSS feed and a torrent Indexer list the same quality at the same
// priority: the Usenet Release is taken, because seeders only tell torrents
// apart. A better torrent still wins.
func TestFeed_UsenetRSSBesideTorrents(t *testing.T) {
	const usenet, torrent = web1080, "Dune.Part.Two.2024.1080p.WEB-DL.DDP5.1.H.265-OTHER"
	for _, tc := range []struct {
		name, torrent, want string
	}{
		{"same quality", torrent, usenet},
		{"better torrent", br1080, br1080},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pub := time.Now().Add(-time.Hour)
			tor, nzb := &liveFeed{}, &liveFeed{}
			tor.set(feedOf(item(tc.torrent, pub, 500, "")))
			nzb.set(feedOf(nzbItem(usenet, pub)))
			f := seed(t, tor.url(t))
			rss := addSource(t, f.s, "Usenet RSS", nzb.url(t), 25, "enabled")
			exec(t, f, "UPDATE sources SET format = 'rss', protocol = 'usenet' WHERE id = ?", rss)
			feedOn(t, f)
			var got domain.Release
			sr := &Searcher{Store: f.s, OnChosen: func(ctx context.Context, _, rel int64) {
				_ = database.Get(ctx, f.s.Read(), "releases", rel, &got)
			}}
			if j := runKind(t, f, sr, jobs.KindFeedCheck, nil, nil); j.State != "done" {
				t.Fatalf("feed job %s %v", j.State, j.Error)
			}
			if got.Name != tc.want {
				t.Fatalf("chose %q (%s), want %q; verdict %v", got.Name, got.Protocol, tc.want, got.Verdict)
			}
		})
	}
}

// A Usenet download that failed does not stop the torrent of the same name,
// and the other way round. The failed one, fake files and a turn-down by a
// person stay refused.
func TestSearch_OtherProtocolAfterFailure(t *testing.T) {
	f := seed(t, "")
	src := domain.Source{Name: "S", Priority: 25}
	id := addRelease(t, f, web1080, "turned_down")
	c, err := (&Searcher{Store: f.s}).loadSlot(context.Background(), f.slotID)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		was, why, now string
		passes        bool
	}{
		{"usenet", "the download failed: missing articles", "torrent", true},
		{"torrent", "the download failed: no files", "usenet", true},
		{"usenet", "the download failed: missing articles", "usenet", false},
		{"usenet", "the download failed: fake files instead of the media: a.exe", "torrent", false},
		{"usenet", "the download failed: dangerous files: a.exe", "torrent", false},
		{"usenet", "the download failed: marked failed by Sam", "torrent", false},
		{"usenet", "the download failed: the Downloader says Aborted, unwanted extension detected", "torrent", false},
		{"usenet", "the download failed: the Downloader says Marked bad in NZBGet (DELETED/BAD)", "torrent", false},
		{"usenet", "the download failed: the Downloader says Repair failed, not enough repair blocks", "torrent", true},
		{"usenet", "turned down by hand", "torrent", false},
	} {
		exec(t, f, "UPDATE releases SET protocol = ?, verdict = json_object('turned_down_reason', ?) WHERE id = ?", tc.was, tc.why, id)
		it := Item{Title: web1080, Link: "http://x/a", Size: 4 << 30, Protocol: tc.now, Published: time.Now().Add(-time.Hour)}
		_, vs, err := (&Searcher{Store: f.s}).judgeAll(context.Background(), c, []found{{src: src, item: it}}, true, false, false)
		if err != nil {
			t.Fatal(err)
		}
		if vs[0].Passed != tc.passes {
			t.Errorf("%s after %s %q: passed %v, want %v: %v", tc.now, tc.was, tc.why, vs[0].Passed, tc.passes, vs[0].Reasons)
		}
	}
}

// A season pack whose Usenet download failed is not picked again, while the
// torrent of the same name is.
func TestSearch_PackAfterFailure(t *testing.T) {
	const pack = "Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL"
	f := seedShow(t, "", nil)
	id := addRelease(t, f.fixture, pack, "turned_down")
	eps := []string{"S01E01", "S01E02", "S01E03"}
	exec(t, f.fixture, `UPDATE releases SET protocol = 'usenet', matched_slot_ids = json_array(?, ?, ?),
		verdict = json_object('turned_down_reason', 'the download failed: missing articles') WHERE id = ?`, f.slots[eps[0]], f.slots[eps[1]], f.slots[eps[2]], id)
	sr := &Searcher{Store: f.s}
	ctx := context.Background()
	set, err := sr.loadShow(ctx, mustTitle(t, f), mustVersion(t, f))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range eps {
		set.target[f.slots[l]] = true
	}
	for protocol, want := range map[string]bool{"usenet": false, "torrent": true} {
		it := Item{Title: pack, Size: 3600 << 20, Protocol: protocol, Published: time.Now().Add(-time.Hour)}
		_, vs, err := sr.judgeShow(ctx, set, []found{{src: domain.Source{ID: f.srcID}, item: it}}, false, false, sr.showRules(ctx))
		if err != nil {
			t.Fatal(err)
		}
		if vs[0].Passed != want {
			t.Errorf("%s pack: passed %v, want %v: %v", protocol, vs[0].Passed, want, vs[0].Reasons)
		}
	}
}

// An album whose download failed is not picked again on the same protocol.
func TestAlbumSearch_NotAgainAfterFailure(t *testing.T) {
	ms := &musicServer{answer: func(url.Values) []string { return []string{flac} }}
	f := seedArtist(t, ms.start(t))
	sr := &Searcher{Store: f.s}
	f.albumJob(t, sr, lta, map[string]any{"choose": false})
	if err := sr.TurnDown(context.Background(), relByName(t, f.fixture, flac).ID, "the download failed: no files", domain.System); err != nil {
		t.Fatal(err)
	}
	f.albumJob(t, sr, lta, nil)
	if st := f.state(t, ltaTracks[0]); st != mediafiles.SlotWanted {
		t.Fatalf("failed Release picked again: %s", st)
	}
}
