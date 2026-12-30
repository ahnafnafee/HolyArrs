package sources

import (
	"context"
	"database/sql"
	"errors"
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

func TestFakeListing_Unrelated(t *testing.T) {
	own := ownNames(mediafiles.Title{Name: "Attack on Titan", Aliases: []string{"Shingeki no Kyojin", "L'Attaque des Titans"}})
	for _, tc := range []struct {
		what  string
		names []string
		want  int
	}{
		{"one episode, other tags", []string{"Copper.Valley.S01E01.1080p.WEB-DL-QUILL", "Copper Valley S01E01 720p HDTV x264-OXBOW EZTV", "www.site.org - Copper Valley S01E01"}, 1},
		{"article", []string{"The.Innocent.S01.1080p", "Innocent.S01.1080p"}, 1},
		{"a pack also listed as its episodes", []string{"Copper.Valley.S01E01.1080p", "Copper.Valley.S01E02.1080p", "Copper.Valley.S01E03.1080p", "Copper.Valley.S01.1080p"}, 1},
		{"a series pack also listed by season", []string{"Copper.Valley.S01.1080p", "Copper.Valley.S03.1080p", "Copper.Valley.S05.1080p", "Copper.Valley.S01-S05.1080p"}, 1},
		{"a double episode also listed as each", []string{"Copper.Valley.S01E01.1080p", "Copper.Valley.S01E02.1080p", "Copper.Valley.S01E01E02.1080p"}, 1},
		{"the Title's own other names", []string{"[Grp] Shingeki no Kyojin - 05 [1080p]", "Attack.on.Titan.S01E05.1080p", "L'Attaque.des.Titans.S01E05.FRENCH.1080p", "Атака титанов / Attack on Titan S01E05"}, 1},
		{"original and translated in one", []string{"Glass Orchard (2019) 1080p", "Le Verger de Verre / Glass Orchard 2019"}, 1},
		{"album spellings", []string{"Artist - Low Tide Atlas (2001) [FLAC]", "Artist-Low_Tide_Atlas-WEB-2001-GRP", "Artist - Low Tide Atlas (Remastered) [24bit]"}, 1},
		{"episodes", []string{"Copper.Valley.S01E01.1080p", "Copper.Valley.S01E02.1080p", "Copper.Valley.S01E03.1080p"}, 3},
		{"days", []string{"Night.Desk.2024.01.01.1080p", "Night.Desk.2024.01.02.1080p", "Night.Desk.2024.01.03.1080p"}, 3},
		{"running numbers", []string{"[Grp] Copper Valley - 05 [1080p]", "[Grp] Copper Valley - 06 [1080p]", "[Grp] Copper Valley - 07 [1080p]"}, 3},
		{"titles", []string{"Copper.Valley.S03.1080p", "Iron.Harbor.S03.1080p", "Glass.Orchard.2019.1080p"}, 3},
		{"no title", []string{"", "[1080p]"}, 0},
	} {
		var names []listedName
		for _, n := range tc.names {
			names = append(names, readListed(n, own))
		}
		if got := unrelated(names, 9); len(got) != tc.want && !(tc.want == 0 && len(got) < 2) {
			t.Errorf("%s: %d apart, want %d: %q", tc.what, len(got), tc.want, got)
		}
	}
}

func TestFakeListing_SameSize(t *testing.T) {
	// The ZIPs of the hacked EZTV: 113.06 MiB and a few bytes for each name.
	const zip = 118_552_000
	list := func(names []string, size func(i int) int64, protocol string) []Item {
		var out []Item
		for i, n := range names {
			out = append(out, Item{Title: n, Size: size(i), Protocol: protocol})
		}
		return out
	}
	eps := []string{"Life.Below.S01E01", "Life.Below.S01E02", "Life.Below.S01E03", "Life.Below.S01E04", "Life.Below.S01E05", "Life.Below.S01E06"}
	near := func(i int) int64 { return zip + int64(i%4)*2 }
	for _, tc := range []struct {
		what   string
		items  []Item
		marked int
	}{
		{"named ZIPs", list(eps, near, "torrent"), 6},
		{"among real ones", append(list(eps, near, "torrent"), Item{Title: "Life.Below.S01E07", Size: 1_400_000_000, Protocol: "torrent"}, Item{Title: "Life.Below.S01E08", Size: zip + 90_000, Protocol: "torrent"}), 6},
		{"four are chance", list(eps[:4], near, "torrent"), 0},
		{"rounded or made-up sizes", list(eps, func(int) int64 { return 512 << 20 }, "torrent"), 0},
		{"sizes rounded to a tenth of a MB", list(eps, func(i int) int64 { return zip + int64(i)*104_858 }, "torrent"), 0},
		{"one episode posted again and again", list([]string{eps[0], eps[0] + ".1080p", eps[0] + ".720p", eps[0] + ".WEB", eps[0] + ".x264", eps[0] + ".x265"}, near, "torrent"), 0},
		{"no sizes", list(eps, func(int) int64 { return 0 }, "torrent"), 0},
		{"songs", list(eps, func(i int) int64 { return 8_000_000 + int64(i) }, "torrent"), 0},
		{"Usenet", list(eps, near, "usenet"), 0},
	} {
		n := 0
		for _, it := range markSameSize(tc.items) {
			if it.Fake != "" {
				n++
				if strings.Contains(it.Fake, `"`+it.Title+`"`) {
					t.Errorf("%s: names itself: %s", tc.what, it.Fake)
				}
			}
		}
		if n != tc.marked {
			t.Errorf("%s: %d marked, want %d", tc.what, n, tc.marked)
		}
	}
	long := list(make([]string, 20_000), near, "torrent")
	for i := range long {
		long[i].Title = fmt.Sprintf("Life.Below.S01E01.%d", i)
	}
	start := time.Now()
	if markSameSize(long); time.Since(start) > 10*time.Second {
		t.Errorf("20,000 listings took %s", time.Since(start))
	}
}

func TestFakeListing_MagnetName(t *testing.T) {
	for _, tc := range []struct {
		dn, kind string
		fake     bool
	}{
		{"Copper.Valley.S01E01.1080p.WEB-DL[eztvx.to]", "show", false},
		{"Copper.Valley.S01E01.mkv", "show", false},
		{"Copper.Valley.S01E01.zip[eztvx.to]", "show", true},
		{"Copper+Valley+S01E01.ZIP", "movie", true},
		{"Copper.Valley.S01E01.mkv.exe", "show", true},
		{"Glass.Orchard.2019.1080p.WEB.www.SomeSite.com", "movie", false},
		{"Glass.Orchard.2019.1080p.www.SomeSite.com.mkv", "movie", false},
		{"Glass.Orchard.2019.mkv.scr", "movie", true},
		{"Low.Tide.Atlas.zip", "artist", false},
		{"Low.Tide.Atlas.exe", "artist", true},
		{"", "show", false},
	} {
		if got := noMedia(magnetName("magnet:?xt=urn:btih:"+liveHash+"&dn="+tc.dn), tc.kind); (got != "") != tc.fake {
			t.Errorf("%s %q: %q", tc.kind, tc.dn, got)
		}
	}
	if magnetName("https://site.example/x.zip?dn=x.zip") != "" {
		t.Error("a link that is no magnet")
	}
}

// Names an earlier search kept count: nothing is picked by itself, and a
// person can still take the release.
func TestFakeListing_Search(t *testing.T) {
	const hash = liveHash
	lf := &liveFeed{}
	listing := func(name string) string { return item(name, time.Now().Add(-2*time.Hour), 50, hash) }
	lf.set(feedOf(listing("Iron.Harbor.2019.1080p.WEB-DL")))
	m := seed(t, lf.url(t))
	sr := withDownloads(&Searcher{Store: m.s})
	subject := &domain.Subject{Type: "slot", ID: m.slotID}
	look := map[string]any{"by_hand": true, "choose": false}
	runKind(t, m, sr, jobs.KindSearchSlot, subject, look)
	lf.set(feedOf(listing(web1080)))
	runKind(t, m, sr, jobs.KindSearchSlot, subject, look)
	if r := relByName(t, m, web1080); hasCode(r, "hard.fake_listing") {
		t.Fatalf("two names are enough: %v", reasonCodes(r))
	}
	lf.set(feedOf(listing(web1080), listing("Glass.Orchard.2021.1080p.WEB-DL")))
	runKind(t, m, sr, jobs.KindSearchSlot, subject, map[string]any{"by_hand": true})
	rel := relByName(t, m, web1080)
	if !hasCode(rel, "hard.fake_listing") || rel.State != "refused" || slotState(t, m).State == mediafiles.SlotChosen {
		t.Fatalf("picked: %s %v", rel.State, reasonCodes(rel))
	}
	var force *NeedsForceError
	if _, err := sr.Choose(context.Background(), rel.ID, m.slotID, false, domain.System); !errors.As(err, &force) {
		t.Fatalf("by hand: %v", err)
	}
	if _, err := sr.Choose(context.Background(), rel.ID, m.slotID, true, domain.System); err != nil {
		t.Fatalf("by hand, anyway: %v", err)
	}
	// The next look gets the one name alone: the refusal stays.
	m2 := seed(t, lf.url(t))
	sr2 := withDownloads(&Searcher{Store: m2.s})
	sub2 := &domain.Subject{Type: "slot", ID: m2.slotID}
	for _, name := range []string{"Iron.Harbor.2019.1080p.WEB-DL", web1080} {
		lf.set(feedOf(listing(name)))
		runKind(t, m2, sr2, jobs.KindSearchSlot, sub2, look)
	}
	lf.set(feedOf(listing(web1080), listing("Glass.Orchard.2021.1080p.WEB-DL")))
	runKind(t, m2, sr2, jobs.KindSearchSlot, sub2, look)
	lf.set(feedOf(listing(web1080)))
	runKind(t, m2, sr2, jobs.KindSearchSlot, sub2, look)
	if r := relByName(t, m2, web1080); !hasCode(r, "hard.fake_listing") {
		t.Fatalf("forgotten: %v", reasonCodes(r))
	}
}

// tvItem is a listing with its own size and, when given, info hash.
func tvItem(name string, size int64, hash string) string {
	x := strings.Replace(item(name, time.Now().Add(-2*time.Hour), 50, hash), `length="4294967296"`, fmt.Sprintf(`length="%d"`, size), 1)
	return x
}

// The hacked EZTV as reported: every episode another torrent, the sizes bytes
// apart. The feed picks none, also when only one of them is new to it.
func TestFakeListing_Feed(t *testing.T) {
	name := func(e int) string { return fmt.Sprintf("Copper.Valley.S01E%02d.1080p.WEB-DL.H.264-QUILL", e) }
	for _, fake := range []bool{true, false} {
		lf := &liveFeed{}
		var list []string
		for e := 1; e <= 8; e++ {
			size := int64(1_552_000_000 + e*2)
			if !fake {
				size += int64(e) * 7_000_000
			}
			list = append(list, tvItem(name(e), size, fmt.Sprintf("%040x", e)))
		}
		lf.set(feedOf(list...))
		f := seedShow(t, lf.url(t), nil)
		sr := withDownloads(&Searcher{Store: f.s})
		runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
		rel := relByName(t, f.fixture, name(1))
		if hasCode(rel, "hard.fake_listing") != fake || (f.state(t, "S01E01") == mediafiles.SlotChosen) == fake {
			t.Fatalf("fake %v: episode %s, release %s %v", fake, f.state(t, "S01E01"), rel.State, reasonCodes(rel))
		}
	}
}

// A magnet that leads to a ZIP is not picked, and its hash is known from the
// link alone, so the next listing of it is refused too.
func TestFakeListing_Magnet(t *testing.T) {
	magnet := func(name, dn string) string {
		x := tvItem(name, 4<<30, "")
		from := strings.Index(x, `url="`) + 5
		return x[:from] + "magnet:?xt=urn:btih:" + liveHash + "&amp;dn=" + dn + x[from+strings.Index(x[from:], `"`):]
	}
	lf := &liveFeed{}
	m := seed(t, lf.url(t))
	sr := withDownloads(&Searcher{Store: m.s})
	for _, dn := range []string{"x.zip", "x"} {
		lf.set(feedOf(magnet(web1080, dn)))
		runKind(t, m, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: m.slotID}, map[string]any{"by_hand": true})
		if r := relByName(t, m, web1080); !hasCode(r, "hard.fake_listing") || r.InfoHash == nil || *r.InfoHash != liveHash {
			t.Fatalf("%s: %s %v, hash %v", dn, r.State, reasonCodes(r), r.InfoHash)
		}
	}
}

// A Release that waits is looked at again right before it is sent.
func TestFakeListing_Held(t *testing.T) {
	for _, others := range [][]string{nil, {"Iron.Harbor.S02E01.1080p", "Glass.Orchard.S01E01.1080p"}} {
		ts := &tvServer{answer: func(url.Values) []string { return nil }}
		f := seedShow(t, ts.start(t), nil)
		id, hash := f.slots["S01E01"], liveHash
		if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
			rel := &domain.Release{SourceID: f.srcID, Name: "Copper.Valley.S01E01.1080p.WEB-DL.H.264-QUILL", LinkRef: "x", Protocol: "torrent", InfoHash: &hash,
				Flags: []string{}, Parsed: map[string]any{}, MatchedSlotIDs: []int64{id}, FoundBy: "feed", State: "held", Verdict: map[string]any{"pick_slot_ids": []int64{id}}}
			if _, err := database.Insert(tx, "releases", rel, domain.System); err != nil {
				return err
			}
			for _, name := range others {
				o := &domain.Release{SourceID: f.srcID, Name: name, LinkRef: "y", Protocol: "torrent", InfoHash: &hash,
					Flags: []string{}, Parsed: map[string]any{}, MatchedSlotIDs: []int64{}, FoundBy: "feed", State: "refused", Verdict: map[string]any{}}
				if _, err := database.Insert(tx, "releases", o, domain.System); err != nil {
					return err
				}
			}
			_, err := tx.Exec("UPDATE slots SET state = 'held', held_release_id = ?, next_try_at = ? WHERE id = ?", rel.ID, database.FormatTime(time.Now().Add(-time.Minute)), id)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		want := mediafiles.SlotChosen
		if others != nil {
			want = mediafiles.SlotWanted
		}
		if _, err := (&Searcher{Store: f.s}).grabHeld(context.Background(), domain.System, nil, time.Now().UTC()); err != nil || f.state(t, "S01E01") != want {
			t.Fatalf("listed as well under %v: episode is %s, want %s (%v)", others, f.state(t, "S01E01"), want, err)
		}
	}
}

// Prowlarr links to its own download address and gives the magnet beside it.
func TestFakeListing_MagnetBeside(t *testing.T) {
	x := strings.Replace(tvItem(web1080, 4<<30, ""), "</item>", `<torznab:attr name="magneturl" value="magnet:?xt=urn:btih:`+liveHash+`&amp;dn=Glass.zip"/></item>`, 1)
	lf := &liveFeed{}
	lf.set(feedOf(x))
	m := seed(t, lf.url(t))
	runKind(t, m, withDownloads(&Searcher{Store: m.s}), jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: m.slotID}, map[string]any{"by_hand": true})
	if r := relByName(t, m, web1080); !hasCode(r, "hard.fake_listing") {
		t.Fatalf("%s %v", r.State, reasonCodes(r))
	}
}

// After a failed download the next pick comes from the stored results. A fake
// one without an info hash is known there by its verdict.
func TestFakeListing_StoredAgain(t *testing.T) {
	name := func(e int) string { return fmt.Sprintf("Copper.Valley.S01E%02d.1080p.WEB-DL.H.264-QUILL", e) }
	lf := &liveFeed{}
	var list []string
	for e := 1; e <= 6; e++ {
		list = append(list, tvItem(name(e), int64(1_552_000_000+e*2), ""))
	}
	lf.set(feedOf(list...))
	f := seedShow(t, lf.url(t), nil)
	sr := withDownloads(&Searcher{Store: f.s})
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E01"]}, map[string]any{"by_hand": true})
	rel := relByName(t, f.fixture, name(1))
	var src domain.Source
	if err := database.Get(context.Background(), f.s.Read(), "sources", rel.SourceID, &src); err != nil || !hasCode(rel, "hard.fake_listing") {
		t.Fatalf("%v %v", err, reasonCodes(rel))
	}
	vs := []mediafiles.Verdict{{Passed: true}}
	if sr.refuseFake(context.Background(), mediafiles.Title{Kind: "show", Name: "Copper Valley"}, []found{foundAgain(rel, src)}, vs); vs[0].Passed {
		t.Fatal("the stored listing passes")
	}
}

// Two Sources list one torrent and only the copy dedupe drops shows the ZIP.
func TestFakeListing_OtherCopyShowsIt(t *testing.T) {
	f := seed(t, "http://src")
	link := "magnet:?xt=urn:btih:" + liveHash + "&dn="
	all := dedupe([]found{
		{src: domain.Source{ID: f.srcID}, item: Item{Title: web1080, Protocol: "torrent", InfoHash: liveHash, Link: link + "x"}},
		{src: domain.Source{ID: f.srcID + 1}, item: Item{Title: web1080, Protocol: "torrent", InfoHash: liveHash, Link: link + "x.zip"}},
	})
	vs := []mediafiles.Verdict{{Passed: true}}
	(&Searcher{Store: f.s}).refuseFake(context.Background(), mediafiles.Title{Kind: "movie", Name: "Dune"}, all, vs)
	if len(all) != 1 || vs[0].Passed {
		t.Fatalf("%d kept, passed %v", len(all), vs[0].Passed)
	}
}

// One hash on many names is one size, which the size rule leaves alone. The hash
// tells, also when all other names are of Titles nobody wants.
func TestFakeListing_OneHashInAnswer(t *testing.T) {
	names := []string{"Copper.Valley.S01E01.1080p.WEB-DL.H.264-QUILL", "Iron.Harbor.S01E01", "Glass.Orchard.S01E01", "Night.Desk.S01E01", "Low.Tide.S01E01", "Red.Lantern.S01E01"}
	for _, n := range []int{1, 6} {
		var list []string
		for _, name := range names[:n] {
			list = append(list, tvItem(name, 1_552_000_000, liveHash))
		}
		lf := &liveFeed{}
		lf.set(feedOf(list...))
		f := seedShow(t, lf.url(t), nil)
		runKind(t, f.fixture, withDownloads(&Searcher{Store: f.s}), jobs.KindFeedCheck, nil, nil)
		rel := relByName(t, f.fixture, names[0])
		if fake := n == 6; (f.state(t, "S01E01") == mediafiles.SlotChosen) == fake || hasCode(rel, "hard.fake_listing") != fake {
			t.Fatalf("%d names: episode %s, %s %v", n, f.state(t, "S01E01"), rel.State, reasonCodes(rel))
		}
	}
}

// A search for one Title says nothing about another Title's release, whose
// other names it does not know.
func TestFakeListing_OtherTitle(t *testing.T) {
	f := seed(t, "http://src")
	all := []found{{src: domain.Source{ID: f.srcID}, item: Item{Title: "Attack.on.Titan.S04", Protocol: "torrent", InfoHash: liveHash}, sameHash: []string{"Shingeki.no.Kyojin.S04", "L'Attaque.des.Titans.S04"}}}
	refuse := func(ti mediafiles.Title, v mediafiles.Verdict) bool {
		vs := []mediafiles.Verdict{v}
		(&Searcher{Store: f.s}).refuseFake(context.Background(), ti, all, vs)
		return len(vs[0].Reasons) > 0
	}
	if refuse(mediafiles.Title{Kind: "show", Name: "Titans"}, mediafiles.Verdict{Outcome: "refused"}) {
		t.Error("marked by another Title's search")
	}
	if refuse(mediafiles.Title{Kind: "show", Name: "Attack on Titan", Aliases: []string{"Shingeki no Kyojin", "L'Attaque des Titans"}}, mediafiles.Verdict{Passed: true}) {
		t.Error("its own names")
	}
	// Once refused, any search keeps it so: each writes the verdict anew.
	hash := liveHash
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "releases", &domain.Release{SourceID: f.srcID, Name: "x", LinkRef: "x", Protocol: "torrent", InfoHash: &hash, Flags: []string{}, Parsed: map[string]any{},
			MatchedSlotIDs: []int64{}, FoundBy: "feed", State: "refused", Verdict: map[string]any{"reasons": []map[string]any{{"rule": fakeRule}}}}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !refuse(mediafiles.Title{Kind: "show", Name: "Titans"}, mediafiles.Verdict{Outcome: "refused"}) {
		t.Error("forgotten by another Title's search")
	}
	all[0].item.InfoHash = "f" + liveHash[1:]
	all[0].item.Title, all[0].sameHash = "Red Lantern - Low Tide", []string{"Red Lantern - Glass Orchard", "Red Lantern - Iron Harbor"}
	if !refuse(mediafiles.Title{Kind: "artist", Name: "Red Lantern"}, mediafiles.Verdict{Passed: true}) {
		t.Error("three albums on one hash")
	}
}

// What a person chose although it was refused is not undone while it waits.
func TestFakeListing_HeldByHand(t *testing.T) {
	ts := &tvServer{answer: func(url.Values) []string { return nil }}
	f := seedShow(t, ts.start(t), nil)
	id, hash := f.slots["S01E01"], liveHash
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		rel := &domain.Release{SourceID: f.srcID, Name: "Copper.Valley.S01E01.1080p.WEB-DL.H.264-QUILL", LinkRef: "x", Protocol: "torrent", InfoHash: &hash,
			Flags: []string{}, Parsed: map[string]any{}, MatchedSlotIDs: []int64{id}, FoundBy: "feed", State: "held",
			Verdict: map[string]any{"pick_slot_ids": []int64{id}, "reasons": []map[string]any{{"step": "hard", "rule": fakeRule, "effect": "fail", "detail": "x"}}}}
		if _, err := database.Insert(tx, "releases", rel, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET state = 'held', held_release_id = ?, next_try_at = ? WHERE id = ?", rel.ID, database.FormatTime(time.Now().Add(-time.Minute)), id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Searcher{Store: f.s}).grabHeld(context.Background(), domain.System, nil, time.Now().UTC()); err != nil || f.state(t, "S01E01") != mediafiles.SlotChosen {
		t.Fatalf("episode is %s (%v)", f.state(t, "S01E01"), err)
	}
}

// The site is cleaned: the same names now lead to the real torrents. The
// release sent has the real link, never the one stored for the fake.
func TestFakeListing_SiteRepaired(t *testing.T) {
	name := func(e int) string { return fmt.Sprintf("Copper.Valley.S01E%02d.1080p.WEB-DL.H.264-QUILL", e) }
	answer := func(link string, hash int, size func(e int) int64) string {
		var list []string
		for e := 1; e <= 6; e++ {
			list = append(list, strings.Replace(tvItem(name(e), size(e), fmt.Sprintf("%040x", hash+e)), "http://src/", "http://src/"+link+"/", 1))
		}
		return feedOf(list...)
	}
	lf := &liveFeed{}
	f := seedShow(t, lf.url(t), nil)
	sr := withDownloads(&Searcher{Store: f.s})
	lf.set(answer("fake", 0, func(e int) int64 { return int64(1_552_000_000 + e*2) }))
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	lf.set(answer("real", 100, func(e int) int64 { return int64(1_400_000_000 + e*9_000_000) }))
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	var link string
	if err := f.s.Read().QueryRow("SELECT r.link_ref FROM slots s JOIN releases r ON r.id = s.chosen_release_id WHERE s.id = ?", f.slots["S01E01"]).Scan(&link); err != nil || !strings.Contains(link, "/real/") {
		t.Fatalf("episode %s has %q (%v)", f.state(t, "S01E01"), link, err)
	}
}

// Without a hash the listing itself is remembered: it stays refused when the
// others have left the feed.
func TestFakeListing_FeedMovesOn(t *testing.T) {
	var list []string
	for e := 1; e <= 6; e++ {
		list = append(list, tvItem(fmt.Sprintf("Copper.Valley.S01E%02d.1080p.WEB-DL.H.264-QUILL", e), int64(1_552_000_000+e*2), ""))
	}
	lf := &liveFeed{}
	f := seedShow(t, lf.url(t), nil)
	sr := withDownloads(&Searcher{Store: f.s})
	for _, n := range []int{6, 1, 1} {
		lf.set(feedOf(list[:n]...))
		runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
		if f.state(t, "S01E01") == mediafiles.SlotChosen {
			t.Fatalf("picked with %d in the feed", n)
		}
	}
}
