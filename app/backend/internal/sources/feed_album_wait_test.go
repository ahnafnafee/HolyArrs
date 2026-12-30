package sources

import (
	"context"
	"database/sql"
	"net/url"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const (
	hsFlac      = "Velvet Cartography - Harbour Songs (2021) [FLAC]"
	discography = "Velvet Cartography - Discography (2011-2024) [FLAC]|3000"
	discogName  = "Velvet Cartography - Discography (2011-2024) [FLAC]"
	// otherRecord makes a feed check judge the artist again and fills neither album.
	otherRecord = "Velvet Cartography - Other Record (2015) [FLAC]"
)

var hsTracks = []string{"Harbour Songs 1-1", "Harbour Songs 1-2"}

// twoAlbums is an artist whose two albums are both out and wanted, with a
// download wait set and a feed that lists what feed holds.
func twoAlbums(t *testing.T, feed *[]string) (artistFix, *Searcher) {
	t.Helper()
	ms := &musicServer{answer: func(url.Values) []string { return *feed }}
	f := seedArtist(t, ms.start(t))
	out := database.FormatTime(time.Date(2021, 3, 1, 0, 0, 0, 0, time.UTC))
	exec(t, f.fixture, "UPDATE parts SET release_date = ? WHERE id = ?", out, f.albums[hs])
	exec(t, f.fixture, "UPDATE items SET air_date = ? WHERE part_id = ?", out, f.albums[hs])
	exec(t, f.fixture, "UPDATE slots SET state = 'wanted' WHERE state = 'not_out_yet'")
	exec(t, f.fixture, "UPDATE pick_rules SET body = json_set(body, '$.protocol.wait_minutes_torrent', 100000) WHERE name = ?", mediafiles.LosslessFirstName)
	return f, &Searcher{Store: f.s}
}

// wantTracks checks that every track is in the state.
func (f artistFix) wantTracks(t *testing.T, when string, tracks []string, want mediafiles.SlotState) {
	t.Helper()
	for _, l := range tracks {
		if st := f.state(t, l); st != want {
			t.Errorf("%s %s: %s, want %s", l, when, st, want)
		}
	}
}

// Two albums of one artist are wanted and the feed lists a release of one.
// Judging it for the other album too leaves the first one's wait alone.
func TestAlbumWait_KeptWhenAnotherAlbumIsWanted(t *testing.T) {
	for name, tc := range map[string]struct {
		release        string
		waits, looking []string
	}{
		"judged for the waiting album first": {flac, ltaTracks, hsTracks},
		"judged for the waiting album last":  {hsFlac, hsTracks, ltaTracks},
	} {
		t.Run(name, func(t *testing.T) {
			feed := []string{tc.release + "|150"}
			f, sr := twoAlbums(t, &feed)
			// The second check judges the waiting release again.
			for range 2 {
				runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
				f.wantTracks(t, "after a feed check", tc.waits, mediafiles.SlotHeld)
				f.wantTracks(t, "after a feed check", tc.looking, mediafiles.SlotWanted)
				if rel := relByName(t, f.fixture, tc.release); rel.State != "held" || rel.HoldUntil == nil || RefusedByRules(rel) {
					t.Fatalf("the release is %s until %v (%v), want it held", rel.State, rel.HoldUntil, reasonCodes(rel))
				}
				feed = []string{otherRecord}
			}
			endWait(t, f.fixture)
			runKind(t, f.fixture, sr, jobs.KindGrabHeld, nil, nil)
			f.wantTracks(t, "after the wait", tc.waits, mediafiles.SlotChosen)
			f.wantTracks(t, "after the wait", tc.looking, mediafiles.SlotWanted)
		})
	}
}

// Each album waits on its own release from one feed, and gets it.
func TestAlbumWait_TwoAlbumsEachKeepTheirOwn(t *testing.T) {
	feed := []string{flac, hsFlac + "|150"}
	f, sr := twoAlbums(t, &feed)
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	endWait(t, f.fixture)
	runKind(t, f.fixture, sr, jobs.KindGrabHeld, nil, nil)
	f.wantTracks(t, "after the wait", append(hsTracks[:2:2], ltaTracks...), mediafiles.SlotChosen)
}

// waitingDiscography is twoAlbums with both albums waiting on one discography.
func waitingDiscography(t *testing.T, feed *[]string) (artistFix, *Searcher) {
	t.Helper()
	f, sr := twoAlbums(t, feed)
	setSetting(t, f.fixture, SettingDiscography, "true")
	*feed = []string{discography}
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	rel := relByName(t, f.fixture, discogName)
	for _, l := range append(hsTracks[:2:2], ltaTracks...) {
		if got := heldOn(t, f.fixture, f.slots[l]); got != rel.ID {
			t.Fatalf("%s waits on %d, want the discography %d", l, got, rel.ID)
		}
	}
	*feed = []string{otherRecord}
	return f, sr
}

// A discography that no longer passes for any album frees them all.
func TestAlbumWait_RefusedDiscographyFreesEveryAlbum(t *testing.T) {
	var feed []string
	f, sr := waitingDiscography(t, &feed)
	setSetting(t, f.fixture, SettingDiscography, "false")
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	f.wantTracks(t, "after the refusal", append(hsTracks[:2:2], ltaTracks...), mediafiles.SlotWanted)
	if rel := relByName(t, f.fixture, discogName); rel.State != "refused" || rel.HoldUntil != nil {
		t.Errorf("the discography is %s until %v, want refused", rel.State, rel.HoldUntil)
	}
}

// A discography that stops passing for one album is still fetched for the
// other one that waits on it, whichever is judged first.
func TestAlbumWait_DiscographyRefusedForOneAlbumOnly(t *testing.T) {
	for name, tc := range map[string]struct{ drops, keeps []string }{
		"the first album drops out": {ltaTracks, hsTracks},
		"the last album drops out":  {hsTracks, ltaTracks},
	} {
		t.Run(name, func(t *testing.T) {
			var feed []string
			f, sr := waitingDiscography(t, &feed)
			// One track gets a copy as good, so its album no longer gains as a whole.
			has, copyName := f.slots[tc.drops[0]], "Velvet Cartography - Single (2020) [FLAC 24bit]"
			err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
				fl := &mediafiles.File{SlotIDs: []int64{has}, VersionID: f.verID, RelativePath: "a.flac", Size: 1, AddedAt: time.Now(),
					Languages: []string{}, MediaInfo: map[string]any{}, ReleaseName: &copyName, Origin: "imported", PlacedBy: "copy", Role: "main", State: "present"}
				if _, err := database.Insert(tx, "files", fl, domain.System); err != nil {
					return err
				}
				_, err := tx.Exec("UPDATE slots SET file_id = ? WHERE id = ?", fl.ID, has)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
			f.wantTracks(t, "after the feed check", tc.drops[1:], mediafiles.SlotWanted)
			f.wantTracks(t, "after the feed check", tc.keeps, mediafiles.SlotHeld)
			endWait(t, f.fixture)
			runKind(t, f.fixture, sr, jobs.KindGrabHeld, nil, nil)
			f.wantTracks(t, "after the wait", tc.keeps, mediafiles.SlotChosen)
			f.wantTracks(t, "after the wait", tc.drops[1:], mediafiles.SlotWanted)
		})
	}
}

// The wait on a discography ends and a feed check comes first: every album
// that waits on it gets it, not only the first one judged.
func TestAlbumWait_OverDuringAFeedCheck(t *testing.T) {
	var feed []string
	f, sr := waitingDiscography(t, &feed)
	f.waitOver(t)
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	f.wantTracks(t, "after the feed check", append(hsTracks[:2:2], ltaTracks...), mediafiles.SlotChosen)
	if rel := relByName(t, f.fixture, discogName); rel.State != "chosen" || len(PickSlots(rel)) != len(hsTracks)+len(ltaTracks) {
		t.Errorf("the discography is %s for %v, want chosen for every track", rel.State, PickSlots(rel))
	}
}

// A person turns the discography down while a feed check is between two albums.
// It stays turned down, so no later search takes it again.
func TestAlbumWait_TurnedDownDuringAFeedCheck(t *testing.T) {
	var feed []string
	f, sr := waitingDiscography(t, &feed)
	id := relByName(t, f.fixture, discogName).ID
	t.Cleanup(func() { beforeSettle = nil })
	beforeSettle = func(int64) {
		beforeSettle = nil
		if err := sr.TurnDown(t.Context(), id, "", domain.System); err != nil {
			t.Error(err)
		}
	}
	runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
	f.wantTracks(t, "after the feed check", append(hsTracks[:2:2], ltaTracks...), mediafiles.SlotWanted)
	if st := relByName(t, f.fixture, discogName).State; st != "turned_down" {
		t.Errorf("the discography is %s, want turned down", st)
	}
}

// A release that several albums take is one download. It is asked for once, when
// every album has it: one chosen after the send started may not get into it.
// A download fills one copy, so another copy waiting on it is left out.
func TestAlbumWait_OneSendForEveryAlbum(t *testing.T) {
	all := append(hsTracks[:2:2], ltaTracks...)
	for name, tc := range map[string]struct{ waits, twoCopies bool }{
		"chosen at once":              {},
		"after a wait":                {waits: true},
		"after a wait for two copies": {waits: true, twoCopies: true},
	} {
		t.Run(name, func(t *testing.T) {
			feed := []string{discography}
			f, sr := twoAlbums(t, &feed)
			setSetting(t, f.fixture, SettingDiscography, "true")
			if tc.twoCopies {
				f.addCopy(t)
			}
			if tc.waits {
				runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
				f.wantTracks(t, "after the first feed check", all, mediafiles.SlotHeld)
				feed = []string{otherRecord}
			}
			f.waitOver(t)
			sends := 0
			sr.OnChosen = func(context.Context, int64, int64) {
				sends++
				f.wantTracks(t, "when the send is asked for", all, mediafiles.SlotChosen)
			}
			runKind(t, f.fixture, sr, jobs.KindFeedCheck, nil, nil)
			f.wantTracks(t, "after the feed check", all, mediafiles.SlotChosen)
			if sends != 1 {
				t.Errorf("the discography was asked for %d times, want once", sends)
			}
		})
	}
}

// waitOver ends every wait and takes the wait off, as when its time has come.
func (f artistFix) waitOver(t *testing.T) {
	t.Helper()
	exec(t, f.fixture, "UPDATE pick_rules SET body = json_set(body, '$.protocol.wait_minutes_torrent', 0) WHERE name = ?", mediafiles.LosslessFirstName)
	endWait(t, f.fixture)
}

// addCopy gives the artist a second Version that wants every track too.
func (f artistFix) addCopy(t *testing.T) {
	t.Helper()
	err := f.s.Write(t.Context(), func(tx *sql.Tx) error {
		var v mediafiles.Version
		if err := database.Get(t.Context(), tx, "versions", f.verID, &v); err != nil {
			return err
		}
		v.ID, v.Label, v.FolderName, v.IsMain = 0, "Second", v.FolderName+" Second", false
		if _, err := database.Insert(tx, "versions", &v, domain.System); err != nil {
			return err
		}
		for _, id := range f.slots {
			var sl mediafiles.Slot
			if err := database.Get(t.Context(), tx, "slots", id, &sl); err != nil {
				return err
			}
			if _, err := database.Insert(tx, "slots", &mediafiles.Slot{ItemID: sl.ItemID, VersionID: v.ID, State: mediafiles.SlotWanted}, domain.System); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
