package library

import (
	"context"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// leftOutMusic answers one album's Pressings as a list with editions left out.
type leftOutMusic struct {
	*fakeMusic
	album string
	ps    []metadata.Pressing
	wait  time.Duration // how long the last ask was given
}

func (l *leftOutMusic) Pressings(ctx context.Context, id string) ([]metadata.Pressing, error) {
	if end, ok := ctx.Deadline(); ok {
		l.wait = time.Until(end)
	}
	if l.album == id {
		return l.ps, metadata.ErrEditionsLeftOut
	}
	return l.fakeMusic.Pressings(ctx, id)
}

// #2211: when the edition that could not be read is the official one, the
// bootlegs that came do not take the album out of the Library: it is asked
// again on the next run.
func TestRefreshArtistLeftOutEditionKeepsTheAlbum(t *testing.T) {
	svc, s, fm, _ := musicService(t)
	lo := &leftOutMusic{fakeMusic: fm, album: rgOld, ps: fm.pressings[rgBoot]}
	svc.Artists = lo
	id := addLabArtist(t, svc, AlbumsAll)
	if al := albumsOf(t, s, id); !al[rgOld].Included || !al[rgOld].Keep || al[rgBoot].Included {
		t.Fatalf("after the left-out read: old %+v, bootleg %+v", al[rgOld], al[rgBoot])
	}
	var fetched any
	if err := s.Read().QueryRow("SELECT refreshed_at FROM titles WHERE id = ?", id).Scan(&fetched); err != nil || fetched != nil {
		t.Fatalf("the artist is not asked again: %v %v", fetched, err)
	}
	// The editions that came do count: they are used.
	lo.ps = fm.pressings[rgOld][:1]
	res, err := svc.RefreshArtist(context.Background(), id, domain.System, nil)
	if err != nil || res.AlbumsFailed != 0 || chosenOf(t, s, albumsOf(t, s, id)[rgOld].ID).MBID != relOldUS {
		t.Fatalf("%+v %v", res, err)
	}
}

// Picking an edition while approving a Request does not wait minutes.
func TestChooseEditionWaitIsBounded(t *testing.T) {
	svc, s, fm, _ := musicService(t)
	lo := &leftOutMusic{fakeMusic: fm}
	svc.Artists = lo
	id, _, err := svc.AddArtist(context.Background(), labArtist, ArtistAddOptions{Albums: AlbumsAll}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := svc.ChooseEdition(context.Background(), albumsOf(t, s, id)[rgOld].ID, relOldDx, domain.System)
	if err != nil || !ok || lo.wait <= 0 || lo.wait > chooseEditionWait {
		t.Fatalf("chosen %v, %v, given %s", ok, err, lo.wait)
	}
}
