package library

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// editionsOf lists an artist's extra edition rows of album rg.
func editionsOf(t *testing.T, s *database.Store, titleID int64, rg string) []mediafiles.Part {
	t.Helper()
	ps, err := database.Select[mediafiles.Part](context.Background(), s.Read(), "parts",
		"title_id = ? AND kind = 'album' AND json_extract(source_ids, '$.musicbrainz') = ? AND json_extract(source_ids, '$.edition') IS NOT NULL", titleID, rg)
	if err != nil {
		t.Fatal(err)
	}
	return ps
}

func pressingOf(t *testing.T, s *database.Store, partID int64, mbid string) domain.AlbumPressing {
	t.Helper()
	ps, err := database.Select[domain.AlbumPressing](context.Background(), s.Read(), "pressings", "part_id = ? AND mbid = ?", partID, mbid)
	if err != nil || len(ps) != 1 {
		t.Fatalf("pressing %s of %d: %v %v", mbid, partID, ps, err)
	}
	return ps[0]
}

// TestKeepEdition: keeping the deluxe edition of Old Days next to the
// US CD gives it its own album row with its own four tracks and Slots; the
// album keeps its three. Both survive a refresh, the extra row keeps the
// deluxe, and the album's rule never picks the kept deluxe again.
func TestKeepEdition(t *testing.T) {
	svc, s, fm, _ := musicService(t)
	ctx := context.Background()
	id := addLabArtist(t, svc, AlbumsAll)
	main := albumsOf(t, s, id)[rgOld].ID
	own := chosenOf(t, s, main).MBID
	dx := pressingOf(t, s, main, relOldDx)
	e, err := svc.KeepEdition(ctx, main, dx.ID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if e.Edition() != relOldDx || e.SourceIDs["musicbrainz"] != rgOld || !e.KeepUpToDate || !e.Included || e.ReleaseDate == nil || e.ReleaseDate.Year() != 2011 {
		t.Fatalf("edition row %+v", e)
	}
	check := func(when string) {
		t.Helper()
		if tr := tracksOf(t, s, main); len(tr) != 3 {
			t.Fatalf("%s: album tracks %+v", when, tr)
		}
		tr := tracksOf(t, s, e.ID)
		if len(tr) != 4 || tr[3].Disc != 2 || tr[0].SlotID == 0 || tr[0].State != mediafiles.SlotWanted {
			t.Fatalf("%s: edition tracks %+v", when, tr)
		}
		if p := chosenOf(t, s, main); p.MBID != own {
			t.Fatalf("%s: album edition %s", when, p.MBID)
		}
		if p := chosenOf(t, s, e.ID); p.MBID != relOldDx || p.ChosenBy != "person" {
			t.Fatalf("%s: extra edition %+v", when, p)
		}
	}
	check("after keeping")
	if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	check("after a refresh")
	if n := len(editionsOf(t, s, id, rgOld)); n != 1 {
		t.Fatalf("%d extra rows after a refresh", n)
	}
	// The rule (most tracks would pick the deluxe) skips the kept edition.
	var t0 mediafiles.Title
	if err := database.Get(ctx, s.Read(), "titles", id, &t0); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE pressings SET chosen = 0 WHERE part_id = ?", main); err != nil {
			return err
		}
		fm.mu.Lock()
		ps := fm.pressings[rgOld]
		fm.mu.Unlock()
		_, err := syncPressingsTx(ctx, tx, t0, main, ps, false, PressingMostTracks, now, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if p := chosenOf(t, s, main); p.MBID == relOldDx {
		t.Fatal("the rule picked the edition kept as its own album")
	}
}

// TestKeepEditionRefused is the table of editions that cannot be kept.
func TestKeepEditionRefused(t *testing.T) {
	svc, s, _, _ := musicService(t)
	ctx := context.Background()
	id := addLabArtist(t, svc, AlbumsAll)
	al := albumsOf(t, s, id)
	main := al[rgOld].ID
	own, twin := chosenOf(t, s, main).MBID, relOldUS
	if own == relOldUS {
		twin = relOldXW
	}
	dx := pressingOf(t, s, main, relOldDx)
	e, err := svc.KeepEdition(ctx, main, dx.ID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	mid, _ := database.Select[domain.AlbumPressing](ctx, s.Read(), "pressings", "part_id = ?", al[rgMid].ID)
	for _, c := range []struct {
		name     string
		part, pr int64
		want     error
	}{
		{"the album's own edition", main, pressingOf(t, s, main, own).ID, ErrEditionIsAlbum},
		{"same name, no difference", main, pressingOf(t, s, main, twin).ID, ErrEditionSameName},
		{"kept twice", main, dx.ID, ErrEditionKept},
		{"from an extra edition", e.ID, pressingOf(t, s, e.ID, relOldUS).ID, ErrEditionOfEdition},
		{"another album's edition", main, mid[0].ID, ErrNoSuchPressing},
		{"not an album", 999999, dx.ID, ErrNotAlbum},
		{"album left out by kinds", al[rgLive].ID, 1, ErrAlbumNotIncluded},
	} {
		if _, err := svc.KeepEdition(ctx, c.part, c.pr, domain.System); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	if _, err := svc.SetAlbum(ctx, e.ID, nil, pressingOf(t, s, e.ID, relOldUS).ID, domain.System); !errors.Is(err, ErrEditionPinned) {
		t.Errorf("changing an extra edition's edition: %v", err)
	}
	if _, err := svc.SetAlbum(ctx, main, nil, dx.ID, domain.System); !errors.Is(err, ErrEditionKept) {
		t.Errorf("choosing a kept edition for the album: %v", err)
	}
	if n := len(editionsOf(t, s, id, rgOld)); n != 1 {
		t.Fatalf("%d extra rows", n)
	}
}

// TestKeptEditionGoes: when the source stops listing the kept edition, or
// the whole album, the extra row goes like an album does.
func TestKeptEditionGoes(t *testing.T) {
	for _, c := range []string{"edition", "album"} {
		svc, s, fm, _ := musicService(t)
		ctx := context.Background()
		id := addLabArtist(t, svc, AlbumsAll)
		main := albumsOf(t, s, id)[rgOld].ID
		own := chosenOf(t, s, main).MBID
		if _, err := svc.KeepEdition(ctx, main, pressingOf(t, s, main, relOldDx).ID, domain.System); err != nil {
			t.Fatal(err)
		}
		fm.mu.Lock()
		if c == "edition" {
			fm.pressings[rgOld] = fm.pressings[rgOld][:2]
		} else {
			a := fm.artists[labArtist]
			for i := range a.Albums {
				if a.Albums[i].MBID == rgOld {
					a.Albums = append(a.Albums[:i], a.Albums[i+1:]...)
					break
				}
			}
			fm.artists[labArtist] = a
		}
		fm.mu.Unlock()
		if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
			t.Fatal(err)
		}
		if n := len(editionsOf(t, s, id, rgOld)); n != 0 {
			t.Errorf("%s gone: %d extra rows left", c, n)
		}
		if c == "edition" {
			if p := chosenOf(t, s, main); p.MBID != own {
				t.Errorf("album edition moved to %s", p.MBID)
			}
		}
	}
}

// TestDeleteKeptEdition: deleting a kept edition with no files removes its
// row; deleting the album itself only stops keeping it, as before.
func TestDeleteKeptEdition(t *testing.T) {
	svc, s, _, _ := musicService(t)
	ctx := context.Background()
	id := addLabArtist(t, svc, AlbumsAll)
	main := albumsOf(t, s, id)[rgOld].ID
	e, err := svc.KeepEdition(ctx, main, pressingOf(t, s, main, relOldDx).ID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []int64{e.ID, main} {
		if _, err := svc.RemoveEpisodes(ctx, id, RemoveScope{AlbumID: &part}, RemoveChoice{}, true, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(editionsOf(t, s, id, rgOld)); n != 0 {
		t.Fatalf("%d extra rows after deleting the kept edition", n)
	}
	if a := albumsOf(t, s, id)[rgOld]; a.ID != main || a.Keep {
		t.Fatalf("the album after its delete %+v", a)
	}
}
