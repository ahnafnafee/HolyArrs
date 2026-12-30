package sources

import (
	"context"
	"database/sql"
	"net/url"
	"testing"
)

// A search for an album is not refused because of a namesake the person left
// out of the library (#2773).
func TestAlbumSearch_LeftOutNamesake(t *testing.T) {
	ms := &musicServer{answer: func(url.Values) []string { return []string{"Velvet Cartography - Low Tide Atlas [FLAC]"} }}
	f := seedArtist(t, ms.start(t))
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE parts SET name = ?, included = 0, keep_up_to_date = 0 WHERE id = ?", lta, f.albums[hs])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var grabs int
	sr := &Searcher{Store: f.s, OnChosen: func(context.Context, int64, int64) { grabs++ }}
	j := f.albumJob(t, sr, lta, map[string]any{"by_hand": true})
	if j.State != "done" || grabs == 0 {
		t.Fatalf("job %s, %d grabs, result %v", j.State, grabs, j.Result)
	}
}
