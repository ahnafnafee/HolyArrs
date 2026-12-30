package sources

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// discographyFix is an artist with four wanted albums whose only release is a
// discography. sends counts what was asked for, and a send puts the torrent in
// the Downloader for every track of its copy that is chosen by then.
type discographyFix struct {
	artistFix
	sr     *Searcher
	answer []string
	sends  int
	all    []string
}

var fourAlbums = []string{lta, hs, "Night Ferry", "Salt Roads"}

func seedDiscography(t *testing.T) *discographyFix {
	t.Helper()
	d := &discographyFix{answer: []string{discography}, all: append(hsTracks[:2:2], ltaTracks...)}
	d.artistFix, d.sr = twoAlbums(t, &d.answer)
	d.waitOver(t)
	setSetting(t, d.fixture, SettingDiscography, "true")
	for _, name := range fourAlbums[2:] {
		d.addAlbum(t, name)
		d.all = append(d.all, name+" 1-1")
	}
	d.sr = withDownloads(d.sr)
	d.sr.OnChosen = func(_ context.Context, slotID, relID int64) {
		d.sends++
		d.download(t, slotID, relID)
	}
	return d
}

// addAlbum gives the artist one more wanted album, of one track.
func (d *discographyFix) addAlbum(t *testing.T, name string) {
	t.Helper()
	date := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := d.s.Write(t.Context(), func(tx *sql.Tx) error {
		p := &mediafiles.Part{TitleID: d.titleID, Kind: "album", Name: name, ReleaseType: ptr("album"), ReleaseDate: &date, KeepUpToDate: true,
			Included: true, SourceIDs: map[string]string{}, Pressings: []mediafiles.Pressing{}, SecondaryTypes: []string{}}
		if _, err := database.Insert(tx, "parts", p, domain.System); err != nil {
			return err
		}
		it := &mediafiles.Item{TitleID: d.titleID, PartID: &p.ID, Kind: "track", Numbers: mediafiles.Numbers{Disc: ptr(1), Track: ptr(1)},
			Name: ptr(name + " 1-1"), AirDate: &date, LengthMS: ptr(9 * 60_000), KeepUpToDate: true, SourceIDs: map[string]string{}}
		if _, err := database.Insert(tx, "items", it, domain.System); err != nil {
			return err
		}
		sl := &mediafiles.Slot{ItemID: it.ID, VersionID: d.verID, State: mediafiles.SlotWanted}
		if _, err := database.Insert(tx, "slots", sl, domain.System); err != nil {
			return err
		}
		d.albums[name], d.slots[name+" 1-1"] = p.ID, sl.ID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// download is a send that worked, by the rules of downloads.Manager.Grab: one
// Download for the Slots on the pick list that are chosen for it, of one copy.
func (d *discographyFix) download(t *testing.T, slotID, relID int64) {
	t.Helper()
	var rel domain.Release
	if err := database.Get(context.Background(), d.s.Read(), "releases", relID, &rel); err != nil {
		t.Fatal(err)
	}
	list := PickSlots(rel)
	if !slices.Contains(list, slotID) {
		list = []int64{slotID}
	}
	if err := d.s.Write(context.Background(), func(tx *sql.Tx) error {
		dr := &domain.Downloader{Name: fmt.Sprintf("q%d", relID), Adapter: "qbittorrent", Protocol: "torrent", URL: "http://q", Category: "c", PathMap: []domain.PathMap{}, AfterImport: "leave", State: "ok"}
		if _, err := database.Insert(tx, "downloaders", dr, domain.System); err != nil {
			return err
		}
		dl := &domain.Download{DownloaderID: dr.ID, ReleaseID: &relID, SlotIDs: []int64{slotID}, ExternalID: liveHash, State: "downloading", FilesSeen: []domain.SeenFile{}, StartedBy: domain.System}
		if _, err := database.Insert(tx, "downloads", dl, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE slots SET state = 'downloading', active_download_id = ? WHERE state = 'chosen' AND chosen_release_id = ?
			AND version_id = (SELECT version_id FROM slots WHERE id = ?) AND id IN (SELECT value FROM json_each(?))`, dl.ID, relID, slotID, jsonText(list))
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// searchAll searches the four albums one after another, as a night does.
func (d *discographyFix) searchAll(t *testing.T, params map[string]any) {
	t.Helper()
	for _, a := range fourAlbums {
		if j := d.albumJob(t, d.sr, a, params); j.State != "done" {
			t.Fatalf("%s: job %s %+v", a, j.State, j.Error)
		}
	}
}

func (d *discographyFix) wantOneSend(t *testing.T) {
	t.Helper()
	if d.sends != 1 {
		t.Errorf("the discography was sent %d times, want once", d.sends)
	}
}

// One discography fills every wanted album of the artist, whoever asked.
func TestDiscographySearch_FillsEveryAlbum(t *testing.T) {
	for name, params := range map[string]map[string]any{
		"nightly":                      {"bulk": true},
		"by hand":                      {"by_hand": true},
		"by hand for the whole artist": {"by_hand": true, "kept_only": true},
	} {
		t.Run(name, func(t *testing.T) {
			d := seedDiscography(t)
			d.searchAll(t, params)
			d.wantTracks(t, "after the searches", d.all, mediafiles.SlotDownloading)
			d.wantOneSend(t)
		})
	}
}

// A person picks the discography from the list of one album.
func TestDiscographySearch_PickedFromTheList(t *testing.T) {
	for _, a := range []string{lta, "Night Ferry"} { // several tracks and one track are picked in different ways
		t.Run(a, func(t *testing.T) {
			d := seedDiscography(t)
			d.albumJob(t, d.sr, a, map[string]any{"by_hand": true, "choose": false})
			if _, err := d.sr.Choose(t.Context(), relByName(t, d.fixture, discogName).ID, 0, false, domain.System); err != nil {
				t.Fatal(err)
			}
			d.wantTracks(t, "after the pick", d.all, mediafiles.SlotDownloading)
			d.wantOneSend(t)
		})
	}
}

// Albums nobody wants stay out of it: not kept up to date, not out yet, turned
// down for it, or already with a copy as good.
func TestDiscographySearch_LeavesOtherAlbumsAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(d *discographyFix)
		want    mediafiles.SlotState
	}{
		"not kept up to date": {func(d *discographyFix) {
			exec(t, d.fixture, "UPDATE parts SET keep_up_to_date = 0 WHERE id = ?", d.albums[hs])
		}, mediafiles.SlotWanted},
		"not out yet": {func(d *discographyFix) {
			exec(t, d.fixture, "UPDATE slots SET state = 'not_out_yet' WHERE id IN (?, ?)", d.slots[hsTracks[0]], d.slots[hsTracks[1]])
		}, mediafiles.SlotNotOutYet},
		"in the library": {func(d *discographyFix) {
			exec(t, d.fixture, "UPDATE slots SET state = 'in_library' WHERE id IN (?, ?)", d.slots[hsTracks[0]], d.slots[hsTracks[1]])
		}, mediafiles.SlotInLibrary},
	} {
		t.Run(name, func(t *testing.T) {
			d := seedDiscography(t)
			tc.prepare(d)
			d.albumJob(t, d.sr, lta, nil)
			d.wantTracks(t, "after the search", hsTracks, tc.want)
			d.wantTracks(t, "after the search", append(ltaTracks[:5:5], "Night Ferry 1-1", "Salt Roads 1-1"), mediafiles.SlotDownloading)
			d.wantOneSend(t)
		})
	}
}

// With the setting off a person may still force one onto an album; only that album gets it.
func TestDiscographySearch_ForcedWithTheSettingOff(t *testing.T) {
	d := seedDiscography(t)
	setSetting(t, d.fixture, SettingDiscography, "false")
	d.albumJob(t, d.sr, lta, map[string]any{"by_hand": true, "choose": false})
	if _, err := d.sr.Choose(t.Context(), relByName(t, d.fixture, discogName).ID, 0, true, domain.System); err != nil {
		t.Fatal(err)
	}
	d.wantTracks(t, "after the pick", ltaTracks, mediafiles.SlotDownloading)
	d.wantTracks(t, "after the pick", hsTracks, mediafiles.SlotWanted)
}

// Two copies: a download fills one copy, so the other copy's tracks are never
// chosen for a send that will not come, and keep looking.
func TestDiscographySearch_TwoCopies(t *testing.T) {
	d := seedDiscography(t)
	d.addCopy(t)
	d.searchAll(t, map[string]any{"bulk": true})
	d.wantTracks(t, "after the searches", d.all, mediafiles.SlotDownloading)
	d.wantOneSend(t)
	var second int64
	if err := d.s.Read().QueryRow("SELECT id FROM versions WHERE label = 'Second'").Scan(&second); err != nil {
		t.Fatal(err)
	}
	d.searchAll(t, map[string]any{"bulk": true, "version_id": second})
	var looking int
	if err := d.s.Read().QueryRow("SELECT count(*) FROM slots WHERE version_id = ? AND state = 'wanted'", second).Scan(&looking); err != nil {
		t.Fatal(err)
	}
	if looking != len(d.all) {
		t.Errorf("%d tracks of the second copy are looking, want %d", looking, len(d.all))
	}
	d.wantOneSend(t)
}

// Searches of one artist overlap when Sources are slow. The album still being
// searched gets the discography, and its own search ends without a refusal.
func TestDiscographySearch_WhileAnotherAlbumIsSearched(t *testing.T) {
	d := seedDiscography(t)
	live, once := d.sr.LiveTorrents, sync.Once{}
	// Judging reads the live torrents: the other search runs whole right after that.
	d.sr.LiveTorrents = func(ctx context.Context) (map[string]int64, error) {
		got, err := live(ctx)
		once.Do(func() {
			other := withDownloads(&Searcher{Store: d.s, OnChosen: d.sr.OnChosen})
			d.albumJob(t, other, hs, nil)
		})
		return got, err
	}
	d.albumJob(t, d.sr, lta, nil)
	d.wantTracks(t, "after both searches", d.all, mediafiles.SlotDownloading)
	d.wantOneSend(t)
	var refusals int
	if err := d.s.ReadEvents().QueryRow("SELECT count(*) FROM events WHERE summary LIKE '%no Release passed%'").Scan(&refusals); err != nil {
		t.Fatal(err)
	}
	if refusals != 0 {
		t.Errorf("%d searches say no Release passed", refusals)
	}
}

// With a download wait set each search holds the discography. All of them wait
// on the same one, so one send fills them when the wait is over.
func TestDiscographySearch_AfterAWait(t *testing.T) {
	d := seedDiscography(t)
	exec(t, d.fixture, "UPDATE pick_rules SET body = json_set(body, '$.protocol.wait_minutes_torrent', 100000) WHERE name = ?", mediafiles.LosslessFirstName)
	d.searchAll(t, map[string]any{"bulk": true})
	d.wantTracks(t, "after the searches", d.all, mediafiles.SlotHeld)
	endWait(t, d.fixture)
	runKind(t, d.fixture, d.sr, jobs.KindGrabHeld, nil, nil)
	d.wantTracks(t, "after the wait", d.all, mediafiles.SlotDownloading)
	d.wantOneSend(t)
}

// Albums that wait on the discography get it when a person searches another
// album by hand, or picks it there.
func TestDiscographySearch_TakesTheAlbumsWaitingOnIt(t *testing.T) {
	for name, pick := range map[string]bool{"searched": false, "picked from the list": true} {
		t.Run(name, func(t *testing.T) {
			d := seedDiscography(t)
			exec(t, d.fixture, "UPDATE pick_rules SET body = json_set(body, '$.protocol.wait_minutes_torrent', 100000) WHERE name = ?", mediafiles.LosslessFirstName)
			d.albumJob(t, d.sr, lta, nil)
			d.wantTracks(t, "after the first search", ltaTracks, mediafiles.SlotHeld)
			first := relByName(t, d.fixture, discogName).ID
			d.albumJob(t, d.sr, hs, map[string]any{"by_hand": true, "choose": !pick})
			if pick {
				rel := relByName(t, d.fixture, discogName)
				if rel.ID == first {
					if err := d.s.Read().QueryRow("SELECT max(id) FROM releases WHERE name = ?", discogName).Scan(&rel.ID); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := d.sr.Choose(t.Context(), rel.ID, 0, false, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			d.wantTracks(t, "after the second", d.all, mediafiles.SlotDownloading)
			d.wantOneSend(t)
		})
	}
}

// An album that waits on a release of its own keeps that wait.
func TestDiscographySearch_LeavesAnotherWaitAlone(t *testing.T) {
	d := seedDiscography(t)
	exec(t, d.fixture, "UPDATE pick_rules SET body = json_set(body, '$.protocol.wait_minutes_torrent', 100000) WHERE name = ?", mediafiles.LosslessFirstName)
	d.answer = []string{hsFlac + "|150"}
	d.albumJob(t, d.sr, hs, nil)
	d.wantTracks(t, "after its search", hsTracks, mediafiles.SlotHeld)
	d.answer = []string{discography}
	d.albumJob(t, d.sr, lta, map[string]any{"by_hand": true})
	d.wantTracks(t, "after the other search", hsTracks, mediafiles.SlotHeld)
	d.wantTracks(t, "after the other search", ltaTracks, mediafiles.SlotDownloading)
}

// A Source that gives one pick a day gives a discography once, for every album.
func TestDiscography_GrabLimitCountsItOnce(t *testing.T) {
	for name, run := range map[string]func(t *testing.T, d *discographyFix){
		"search":     func(t *testing.T, d *discographyFix) { d.searchAll(t, map[string]any{"bulk": true}) },
		"feed check": func(t *testing.T, d *discographyFix) { runKind(t, d.fixture, d.sr, jobs.KindFeedCheck, nil, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			d := seedDiscography(t)
			exec(t, d.fixture, "UPDATE sources SET limits = json_set(limits, '$.grabs_per_window', 1, '$.window_seconds', 86400) WHERE id = ?", d.srcID)
			run(t, d)
			d.wantTracks(t, "after it", d.all, mediafiles.SlotDownloading)
			d.wantOneSend(t)
			// The limit itself still holds for the next Release.
			exec(t, d.fixture, "UPDATE slots SET state = 'wanted', active_download_id = NULL, chosen_release_id = NULL")
			exec(t, d.fixture, "UPDATE downloads SET state = 'failed'")
			d.answer = []string{flac}
			d.albumJob(t, d.sr, lta, nil)
			d.wantTracks(t, "over the limit", ltaTracks, mediafiles.SlotHeld)
		})
	}
}

// Only one album was searched and waits. When its wait is over the others get the discography too.
func TestDiscographySearch_WaitOfOneAlbumEnds(t *testing.T) {
	for name, kind := range map[string]string{"by the timer": jobs.KindGrabHeld, "during a feed check": jobs.KindFeedCheck} {
		t.Run(name, func(t *testing.T) {
			d := seedDiscography(t)
			exec(t, d.fixture, "UPDATE pick_rules SET body = json_set(body, '$.protocol.wait_minutes_torrent', 100000) WHERE name = ?", mediafiles.LosslessFirstName)
			d.albumJob(t, d.sr, lta, nil)
			d.wantTracks(t, "after the search", ltaTracks, mediafiles.SlotHeld)
			d.answer = []string{otherRecord}
			d.waitOver(t)
			runKind(t, d.fixture, d.sr, kind, nil, nil)
			d.wantTracks(t, "after the wait", d.all, mediafiles.SlotDownloading)
			d.wantOneSend(t)
		})
	}
}

// An album that shares another one's wait but is taken by something else before
// it settles leaves that wait alone.
func TestDiscographySearch_LostRaceKeepsTheOtherWait(t *testing.T) {
	d := seedDiscography(t)
	exec(t, d.fixture, "UPDATE pick_rules SET body = json_set(body, '$.protocol.wait_minutes_torrent', 100000) WHERE name = ?", mediafiles.LosslessFirstName)
	d.albumJob(t, d.sr, lta, nil)
	t.Cleanup(func() { beforeSettle = nil })
	beforeSettle = func(int64) {
		exec(t, d.fixture, "UPDATE slots SET state = 'downloading' WHERE id IN (?, ?)", d.slots[hsTracks[0]], d.slots[hsTracks[1]])
	}
	d.albumJob(t, d.sr, hs, nil)
	beforeSettle = nil
	endWait(t, d.fixture)
	runKind(t, d.fixture, d.sr, jobs.KindGrabHeld, nil, nil)
	d.wantTracks(t, "after the wait", ltaTracks, mediafiles.SlotDownloading)
}

// The person leaves the page while their pick goes to the other albums: it is still sent.
func TestDiscographySearch_PickOutlivesTheRequest(t *testing.T) {
	d := seedDiscography(t)
	d.albumJob(t, d.sr, lta, map[string]any{"by_hand": true, "choose": false})
	ctx, leave := context.WithCancel(t.Context())
	live := d.sr.LiveTorrents
	d.sr.LiveTorrents = func(ctx context.Context) (map[string]int64, error) {
		leave()
		return live(ctx)
	}
	send := d.sr.OnChosen
	d.sr.OnChosen = func(ctx context.Context, slotID, relID int64) {
		if ctx.Err() == nil {
			send(ctx, slotID, relID)
		}
	}
	if _, err := d.sr.Choose(ctx, relByName(t, d.fixture, discogName).ID, 0, false, domain.System); err != nil {
		t.Fatal(err)
	}
	d.wantTracks(t, "after the pick", d.all, mediafiles.SlotDownloading)
}

// Two albums wait on the discography and only one wait is over: both get it.
func TestDiscographySearch_OneOfTwoWaitsEnds(t *testing.T) {
	d := seedDiscography(t)
	exec(t, d.fixture, "UPDATE pick_rules SET body = json_set(body, '$.protocol.wait_minutes_torrent', 100000) WHERE name = ?", mediafiles.LosslessFirstName)
	d.searchAll(t, map[string]any{"bulk": true})
	exec(t, d.fixture, "UPDATE slots SET next_try_at = '2000-01-01T00:00:00Z' WHERE id IN (SELECT s.id FROM slots s JOIN items i ON i.id = s.item_id WHERE i.part_id = ?)", d.albums[lta])
	runKind(t, d.fixture, d.sr, jobs.KindGrabHeld, nil, nil)
	d.wantTracks(t, "after the first wait", d.all, mediafiles.SlotDownloading)
	d.wantOneSend(t)
}
