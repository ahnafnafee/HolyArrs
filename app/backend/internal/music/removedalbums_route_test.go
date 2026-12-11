package music

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// route: GET /api/v1/titles/{id}/albums
//
// A removed artist's old id lists no albums, and its albums answer 404.
func TestAlbumsOfARemovedArtist(t *testing.T) {
	t.Parallel()
	srv, st, lib, _ := musicSetup(t)
	u := srv.URL + "/api/v1"
	ctx := context.Background()
	var added struct {
		Title struct {
			ID int64 `json:"id"`
		} `json:"title"`
	}
	_ = json.Unmarshal(do(t, "POST", u+"/artists", `{"id":"mbid:`+apiArtist+`","albums":"all"}`, 201), &added)
	if _, err := lib.RefreshArtist(ctx, added.Title.ID, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	at := fmt.Sprintf("%s/titles/%d/albums", u, added.Title.ID)
	var got struct {
		Albums []library.AlbumSummary `json:"albums"`
	}
	_ = json.Unmarshal(do(t, "GET", at, "", 200), &got)
	if len(got.Albums) == 0 {
		t.Fatal("no albums before the removal")
	}
	album := fmt.Sprintf("%s/albums/%d", u, got.Albums[0].ID)
	do(t, "GET", album, "", 200)
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET state = 'removed' WHERE id = ?", added.Title.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if body := string(do(t, "GET", at, "", 200)); json.Unmarshal([]byte(body), &got) != nil || got.Albums == nil || len(got.Albums) != 0 {
		t.Fatalf("a removed artist answers %s", body)
	}
	do(t, "GET", album, "", 404)
	do(t, "GET", album+"/tracks", "", 404)
	do(t, "PUT", album, `{"keep_up_to_date":false}`, 404)
}
