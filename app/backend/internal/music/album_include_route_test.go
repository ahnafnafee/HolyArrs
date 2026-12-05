package music

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// route: PUT /api/v1/albums/{id}
func TestIncludeOneAlbumWithoutChangingKinds(t *testing.T) {
	t.Parallel()
	srv, st, lib, fa := musicSetup(t)
	ctx := context.Background()
	artist := fa.artists[apiArtist]
	artist.Albums = append(artist.Albums, metadata.Album{MBID: "10000000-0000-0000-0000-0000000000ad", Name: "Another EP", PrimaryType: "ep"})
	fa.artists[apiArtist] = artist
	var added struct {
		Title struct{ ID int64 } `json:"title"`
	}
	base := srv.URL + "/api/v1"
	if err := json.Unmarshal(do(t, "POST", base+"/artists", `{"id":"mbid:`+apiArtist+`","album_types":["album"]}`, 201), &added); err != nil {
		t.Fatal(err)
	}
	albums, err := library.Albums(ctx, st.Read(), added.Title.ID)
	if err != nil {
		t.Fatal(err)
	}
	var ep int64
	for _, a := range albums {
		if a.MBID == apiSoon {
			ep = a.ID
			if a.Included {
				t.Fatal("EP already included by album kinds")
			}
		}
	}
	if ep == 0 {
		t.Fatal("EP not found")
	}
	url := fmt.Sprintf("%s/albums/%d", base, ep)
	do(t, "PUT", url, `{"include":true,"folder":"","dry_run":true}`, 400)
	do(t, "PUT", url, `{"include":false}`, 400)
	for _, restore := range []bool{false, true} {
		if restore {
			if _, err := lib.RemoveEpisodes(ctx, added.Title.ID, library.RemoveScope{AlbumID: &ep}, library.RemoveChoice{}, true, domain.System); err != nil {
				t.Fatal(err)
			}
		}
		var included library.AlbumSummary
		if err := json.Unmarshal(do(t, "PUT", url, `{"include":true}`, 200), &included); err != nil {
			t.Fatal(err)
		}
		if !included.Included || !included.KeepUpToDate {
			t.Fatalf("include response: %+v", included)
		}
		if _, err := lib.RefreshArtist(ctx, added.Title.ID, domain.System, nil); err != nil {
			t.Fatal(err)
		}
		albums, err = library.Albums(ctx, st.Read(), added.Title.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range albums {
			if a.Type == "ep" && a.Included != (a.ID == ep) {
				t.Fatalf("selective include lost after refresh: %+v", a)
			}
		}
	}
}
