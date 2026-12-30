package requests

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestStoredEpisodeListsOfAShowAsk(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	res, err := r.svc.AskShow(ctx, r.ana, "tmdb:100", []int{2})
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := r.svc.AskParts(ctx, res.Ask.ID); len(p.Seasons) != 0 {
		t.Fatalf("stored before asked to: %+v", p)
	}
	if err := r.svc.StoreParts(ctx, res.Ask.ID); err != nil {
		t.Fatal(err)
	}
	p, err := r.svc.AskParts(ctx, res.Ask.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Seasons["1"]) != 2 || len(p.Seasons["2"]) != 2 || p.Seasons["2"][0].Name != "Return" {
		t.Fatalf("seasons %+v", p.Seasons)
	}
}

func TestStoredSongListsOfAnArtistAsk(t *testing.T) {
	r := musicRig(t)
	ctx := context.Background()
	fa := r.svc.Library.Artists.(*fakeArtists)
	fa.pressings = map[string][]metadata.Pressing{mFirst: {
		{MBID: "p2", Status: "official", Disambiguation: "deluxe", Tracks: []metadata.Track{{Disc: 1, Number: 1, Name: "A"}, {Disc: 1, Number: 2, Name: "B"}, {Disc: 1, Number: 3, Name: "Bonus"}}},
		{MBID: "p1", Status: "official", Date: "2010", Tracks: []metadata.Track{{Disc: 1, Number: 1, Name: "A", RecordingID: "r1"}, {Disc: 1, Number: 2, Name: "B", RecordingID: "r2"}}},
	}}
	res, err := r.svc.AskArtist(ctx, r.ana, "mbid:"+mArtist, []string{mFirst, mLive})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.svc.StoreParts(ctx, res.Ask.ID); err != nil {
		t.Fatal(err)
	}
	p, err := r.svc.AskParts(ctx, res.Ask.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The plain edition's songs; an album with no songs yet is left out.
	if len(p.Albums) != 1 || len(p.Albums[mFirst]) != 2 || p.Albums[mFirst][1].RecordingID != "r2" {
		t.Fatalf("albums %+v", p.Albums)
	}
}

// cutPressings answers as the metadata server's client does for an album
// with more than one edition: the songs, marked cut. It counts the reads,
// how many ran at once, and those that asked for every edition.
type cutPressings struct {
	*fakeArtists
	hold chan struct{} // when set, a read waits until it is closed
	slow string        // this album's read runs out of its own time

	mu                         sync.Mutex
	reads, running, most, full int
}

func (c *cutPressings) Pressings(ctx context.Context, mbid string) ([]metadata.Pressing, error) {
	c.mu.Lock()
	c.reads++
	c.running++
	c.most = max(c.most, c.running)
	if !metadata.IsOneEdition(ctx) {
		c.full++
	}
	c.mu.Unlock()
	if c.hold != nil {
		<-c.hold
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.running--
	if mbid == c.slow {
		return nil, context.DeadlineExceeded
	}
	return c.fakeArtists.pressings[mbid], metadata.ErrListCut
}

func (c *cutPressings) counts() (reads, running, most, full int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads, c.running, c.most, c.full
}

// An album with several editions is read once, in one request, and its songs
// are kept: every later change of the ask used to read all editions again.
func TestSongListOfAnAlbumWithSeveralEditionsIsKept(t *testing.T) {
	r := musicRig(t)
	ctx := context.Background()
	fa := r.svc.Library.Artists.(*fakeArtists)
	fa.pressings = map[string][]metadata.Pressing{mFirst: {{MBID: "p1", Status: "official", Tracks: []metadata.Track{{Disc: 1, Number: 1, Name: "A", RecordingID: "r1"}}}}}
	c := &cutPressings{fakeArtists: fa}
	r.svc.Library.Artists = c
	res, err := r.svc.AskArtist(ctx, r.ana, "mbid:"+mArtist, []string{mFirst})
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := r.svc.StoreParts(ctx, res.Ask.ID); err != nil {
			t.Fatal(err)
		}
	}
	p, err := r.svc.AskParts(ctx, res.Ask.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Albums[mFirst]) != 1 || p.Albums[mFirst][0].RecordingID != "r1" {
		t.Fatalf("albums %+v", p.Albums)
	}
	if reads, _, _, full := c.counts(); reads != 1 || full != 0 {
		t.Fatalf("%d reads, %d of them for every edition", reads, full)
	}
}

// One album that takes too long does not cost the ask its other albums.
func TestSongListsAfterASlowAlbum(t *testing.T) {
	r := musicRig(t)
	ctx := context.Background()
	fa := r.svc.Library.Artists.(*fakeArtists)
	fa.pressings = map[string][]metadata.Pressing{mSecond: {{MBID: "p1", Status: "official", Tracks: []metadata.Track{{Disc: 1, Number: 1, Name: "A"}}}}}
	r.svc.Library.Artists = &cutPressings{fakeArtists: fa, slow: mFirst}
	res, err := r.svc.AskArtist(ctx, r.ana, "mbid:"+mArtist, []string{mFirst, mSecond})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.svc.StoreParts(ctx, res.Ask.ID); err != nil {
		t.Fatal(err)
	}
	if p, err := r.svc.AskParts(ctx, res.Ask.ID); err != nil || len(p.Albums[mSecond]) != 1 {
		t.Fatalf("albums %+v, %v", p.Albums, err)
	}
}

// An ask left without its songs by an earlier version gets them at start.
func TestBackfillFetchesMissingSongLists(t *testing.T) {
	r := musicRig(t)
	ctx := context.Background()
	fa := r.svc.Library.Artists.(*fakeArtists)
	res, err := r.svc.AskArtist(ctx, r.ana, "mbid:"+mArtist, []string{mFirst})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.svc.StoreParts(ctx, res.Ask.ID); err != nil { // the album list is stored, no songs
		t.Fatal(err)
	}
	fa.pressings = map[string][]metadata.Pressing{mFirst: {{MBID: "p1", Status: "official", Tracks: []metadata.Track{{Disc: 1, Number: 1, Name: "A"}}}}}
	r.svc.PrefetchParts = true
	r.svc.BackfillParts(ctx)
	if p, err := r.svc.AskParts(ctx, res.Ask.ID); err != nil || len(p.Albums[mFirst]) != 1 {
		t.Fatalf("albums %+v, %v", p.Albums, err)
	}
}

// Many asks made together fetch their albums two at a time, and all get them.
func TestSongListsOfManyAsksTakeTurns(t *testing.T) {
	r := musicRig(t)
	ctx := context.Background()
	const asks = 6
	fa := r.svc.Library.Artists.(*fakeArtists)
	fa.pressings = map[string][]metadata.Pressing{}
	c := &cutPressings{fakeArtists: fa, hold: make(chan struct{})}
	r.svc.Library.Artists = c
	r.svc.PrefetchParts = true
	var ids []int64
	for i := range asks {
		artist, album := fmt.Sprintf("a0000000-0000-0000-0000-0000000001%02d", i), fmt.Sprintf("10000000-0000-0000-0000-0000000001%02d", i)
		fa.artists[artist] = metadata.Artist{MBID: artist, Name: fmt.Sprintf("Band %d", i), Status: "running", Albums: []metadata.Album{{MBID: album, Name: "First", PrimaryType: "album", ReleaseDate: "2020-03-06"}}}
		fa.pressings[album] = []metadata.Pressing{{MBID: "p1", Status: "official", Tracks: []metadata.Track{{Disc: 1, Number: 1, Name: "A"}}}}
	}
	for i := range asks {
		res, err := r.svc.AskArtist(ctx, r.ana, fmt.Sprintf("mbid:a0000000-0000-0000-0000-0000000001%02d", i), []string{fmt.Sprintf("10000000-0000-0000-0000-0000000001%02d", i)})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, res.Ask.ID)
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("timed out: %s", what)
			}
		}
	}
	until("two fetches running", func() bool { _, running, _, _ := c.counts(); return running >= 2 })
	time.Sleep(100 * time.Millisecond) // time for a third one to start
	close(c.hold)
	until("every ask has its songs", func() bool {
		for _, id := range ids {
			if p, err := r.svc.AskParts(ctx, id); err != nil || len(p.Albums) != 1 {
				return false
			}
		}
		return true
	})
	if _, _, most, _ := c.counts(); most != 2 {
		t.Fatalf("%d fetches at once, want 2", most)
	}
}
