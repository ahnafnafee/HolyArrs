package importer

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// titleOf is the name of the title an item belongs to, "" when unread.
func titleOf(ctx context.Context, db *sql.DB, itemID int64) string {
	return mediafiles.TitleNameOfItem(ctx, db, itemID)
}

// albumTracks is the album of the track item and the tracks it should hold,
// with their lengths when known. A read error leaves them out: the plugin
// still gets the files.
func albumTracks(ctx context.Context, db *sql.DB, itemID int64) (string, []CheckTrack) {
	album, items, ok, tracksOK := mediafiles.AlbumTracksOf(ctx, db, itemID)
	if !ok {
		return "", nil
	}
	if !tracksOK {
		return album, nil
	}
	out := make([]CheckTrack, 0, len(items))
	for _, it := range items {
		t := CheckTrack{Disc: 1}
		if it.Numbers.Disc != nil {
			t.Disc = *it.Numbers.Disc
		}
		if it.Numbers.Track != nil {
			t.Number = *it.Numbers.Track
		}
		if it.Name != nil {
			t.Title = *it.Name
		}
		if it.LengthMS != nil {
			t.Seconds = (*it.LengthMS + 500) / 1000
		}
		out = append(out, t)
	}
	return album, out
}
