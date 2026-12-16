package importer

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// #1293: import and rename name a disc by the chosen Pressing's format.
func TestAlbumFactsDiscFormats(t *testing.T) {
	w := albumSetup(t, 2)
	ctx := context.Background()
	var part int64
	err := w.s.Write(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT part_id FROM items WHERE id = ?", w.tracks[0]).Scan(&part); err != nil {
			return err
		}
		_, err := database.Insert(tx, "pressings", &domain.AlbumPressing{PartID: part, MBID: "p1", Name: "First Light",
			Formats: []string{"CD", "DVD"}, Tracks: []domain.PressingTrack{}, Chosen: true, ChosenBy: "auto"}, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	f, discs, err := AlbumFacts(ctx, w.s.Read(), "Lab Band", part)
	if err != nil || discs != 2 || !slices.Equal(f.DiscFormats, []string{"CD", "DVD"}) {
		t.Fatalf("discs %d, formats %q, %v", discs, f.DiscFormats, err)
	}
}
