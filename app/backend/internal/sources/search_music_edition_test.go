package sources

import (
	"context"
	"database/sql"
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// #2484: a Release named for an expanded edition that MusicBrainz keeps
// under the album (a Pressing with its own name) is taken for that album;
// a dropped Pressing's name is not.
func TestAlbumSearch_ExpandedEditionName(t *testing.T) {
	const (
		expanded = "Velvet Cartography - Low Tide Atlas: The Deep Water Sessions (2019) [FLAC]"
		dropped  = "Velvet Cartography - Low Tide Atlas: Old Cut (2019) [FLAC]"
	)
	ms := &musicServer{answer: func(url.Values) []string { return []string{expanded, dropped} }}
	f := seedArtist(t, ms.start(t))
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		for _, p := range []domain.AlbumPressing{
			{PartID: f.albums[lta], MBID: "p-std", Name: lta, Chosen: true, ChosenBy: "auto"},
			{PartID: f.albums[lta], MBID: "p-exp", Name: "Low Tide Atlas: The Deep Water Sessions", ChosenBy: "auto"},
			{PartID: f.albums[lta], MBID: "p-old", Name: "Low Tide Atlas: Old Cut", ChosenBy: "auto"},
		} {
			p.Formats, p.Tracks = []string{}, []domain.PressingTrack{}
			if _, err := database.Insert(tx, "pressings", &p, domain.System); err != nil {
				return err
			}
		}
		_, err := tx.Exec("UPDATE pressings SET dropped_at = '2026-01-01T00:00:00Z' WHERE mbid = 'p-old'")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	sr := &Searcher{Store: f.s}
	if j := f.albumJob(t, sr, lta, nil); j.State != "done" {
		t.Fatalf("job %s %+v", j.State, j.Error)
	}
	win := relByName(t, f.fixture, "Velvet Cartography - Low Tide Atlas: The Deep Water Sessions (2019) [FLAC]")
	if win.State != "chosen" || len(PickSlots(win)) != 5 {
		t.Fatalf("expanded edition %s %v %v", win.State, PickSlots(win), reasonCodes(win))
	}
	for _, l := range ltaTracks {
		if st := f.state(t, l); st != mediafiles.SlotChosen {
			t.Fatalf("%s is %s", l, st)
		}
	}
	if r := relByName(t, f.fixture, "Velvet Cartography - Low Tide Atlas: Old Cut (2019) [FLAC]"); !hasCode(r, "match.album") {
		t.Errorf("dropped edition: %v", reasonCodes(r))
	}
}
