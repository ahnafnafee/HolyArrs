package music

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// route: PUT /api/v1/albums/{id}
//
// {"keep_edition": <pressing>} keeps the deluxe of First Light as its own
// album: 201 with the new album, listed next to the album; keeping
// it twice, the album's own edition, or mixing fields is refused.
func TestKeepEditionRoute(t *testing.T) {
	t.Parallel()
	srv, _, lib, _ := musicSetup(t)
	u := srv.URL + "/api/v1"
	var added struct {
		Title struct {
			ID int64 `json:"id"`
		} `json:"title"`
	}
	_ = json.Unmarshal(do(t, "POST", u+"/artists", `{"id":"mbid:`+apiArtist+`","albums":"latest"}`, 201), &added)
	id := added.Title.ID
	if _, err := lib.RefreshArtist(context.Background(), id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	var albums struct {
		Albums []library.AlbumSummary `json:"albums"`
	}
	_ = json.Unmarshal(do(t, "GET", fmt.Sprintf("%s/titles/%d/albums", u, id), "", 200), &albums)
	var album int64
	for _, a := range albums.Albums {
		if a.MBID == apiAlbum {
			album = a.ID
		}
	}
	at := fmt.Sprintf("%s/albums/%d", u, album)
	var one struct {
		Pressings []PressingView `json:"pressings"`
	}
	_ = json.Unmarshal(do(t, "GET", at, "", 200), &one)
	var own, dx int64
	for _, p := range one.Pressings {
		if p.MBID == apiRelB {
			dx = p.ID
		} else if p.Chosen {
			own = p.ID
		}
	}
	var e library.AlbumSummary
	_ = json.Unmarshal(do(t, "PUT", at, fmt.Sprintf(`{"keep_edition":%d}`, dx), 201), &e)
	if !e.Edition || e.MBID != apiAlbum || e.ID == album || e.Tracks != 3 || e.PressingID == 0 {
		t.Fatalf("kept edition %+v", e)
	}
	do(t, "PUT", at, fmt.Sprintf(`{"keep_edition":%d}`, dx), 409)
	do(t, "PUT", at, fmt.Sprintf(`{"keep_edition":%d}`, own), 409)
	do(t, "PUT", at, fmt.Sprintf(`{"keep_edition":%d,"keep_up_to_date":true}`, dx), 400)
	do(t, "PUT", at, `{"keep_edition":99999}`, 404)
	do(t, "PUT", fmt.Sprintf("%s/albums/%d", u, e.ID), fmt.Sprintf(`{"keep_edition":%d}`, own), 409)
	_ = json.Unmarshal(do(t, "GET", fmt.Sprintf("%s/titles/%d/albums", u, id), "", 200), &albums)
	n := 0
	for _, a := range albums.Albums {
		if a.MBID == apiAlbum {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("%d rows for First Light, want the album and its kept edition", n)
	}
}

// route: PUT /api/v1/albums/{id}
//
// {"edition": "<release id>"} makes that edition the chosen Pressing (the
// unmatched-files card asks for it by the id the files are tagged with):
// 200 with the album; an id not of this album is 404, a bad id or mixed
// fields 400.
func TestChooseEditionByReleaseRoute(t *testing.T) {
	t.Parallel()
	srv, _, lib, _ := musicSetup(t)
	u := srv.URL + "/api/v1"
	var added struct {
		Title struct {
			ID int64 `json:"id"`
		} `json:"title"`
	}
	_ = json.Unmarshal(do(t, "POST", u+"/artists", `{"id":"mbid:`+apiArtist+`","albums":"latest"}`, 201), &added)
	if _, err := lib.RefreshArtist(context.Background(), added.Title.ID, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	var albums struct {
		Albums []library.AlbumSummary `json:"albums"`
	}
	_ = json.Unmarshal(do(t, "GET", fmt.Sprintf("%s/titles/%d/albums", u, added.Title.ID), "", 200), &albums)
	var album int64
	for _, a := range albums.Albums {
		if a.MBID == apiAlbum {
			album = a.ID
		}
	}
	at := fmt.Sprintf("%s/albums/%d", u, album)
	do(t, "PUT", at, `{"edition":"`+apiRelB+`"}`, 200)
	var one struct {
		Pressings []PressingView `json:"pressings"`
	}
	_ = json.Unmarshal(do(t, "GET", at, "", 200), &one)
	chosen := ""
	for _, p := range one.Pressings {
		if p.Chosen {
			chosen = p.MBID
		}
	}
	if chosen != apiRelB {
		t.Fatalf("chosen %q, want %q", chosen, apiRelB)
	}
	do(t, "PUT", at, `{"edition":"00000000-0000-4000-8000-0000000000ff"}`, 404)
	do(t, "PUT", at, `{"edition":"not-an-id"}`, 400)
	do(t, "PUT", at, `{"edition":"`+apiRelB+`","keep_up_to_date":true}`, 400)
}
