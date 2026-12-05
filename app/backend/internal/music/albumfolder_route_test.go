package music

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// route: PUT /api/v1/albums/{id}
//
// A folder of the artist's folder is first shown as a dry run (the track
// each file would take, nothing written), then linked.
func TestAlbumFolderLinkRoute(t *testing.T) {
	t.Parallel()
	srv, st, lib, _ := musicSetup(t)
	u := srv.URL + "/api/v1"
	ctx := context.Background()
	var added struct {
		Title struct {
			ID int64 `json:"id"`
		} `json:"title"`
	}
	_ = json.Unmarshal(do(t, "POST", u+"/artists", `{"id":"mbid:`+apiArtist+`","albums":"latest"}`, 201), &added)
	id := added.Title.ID
	if _, err := lib.RefreshArtist(ctx, id, domain.System, nil); err != nil {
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
	var root, artist string
	if err := st.Read().QueryRowContext(ctx, "SELECT lf.path, v.folder_name FROM versions v JOIN library_folders lf ON lf.id = v.library_folder_id WHERE v.title_id = ?", id).Scan(&root, &artist); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, artist, "Odd Name")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"01 - Song 1.mp3", "02 - Song 2.mp3"} {
		if err := os.WriteFile(filepath.Join(dir, f), make([]byte, 2048), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	at := fmt.Sprintf("%s/albums/%d", u, album)
	var out struct {
		Folder library.AlbumFolderLink `json:"folder"`
	}
	_ = json.Unmarshal(do(t, "PUT", at, `{"folder":"","dry_run":true}`, 200), &out)
	if len(out.Folder.Folders) != 1 || out.Folder.Folders[0] != "Odd Name" || len(out.Folder.Preview) != 0 {
		t.Fatalf("folder list %+v", out.Folder)
	}
	_ = json.Unmarshal(do(t, "PUT", at, `{"folder":"Odd Name","dry_run":true}`, 200), &out)
	if !out.Folder.DryRun || out.Folder.Files != 2 || out.Folder.Linked != 2 || len(out.Folder.Preview) != 2 || out.Folder.Preview[0].Track == "" {
		t.Fatalf("dry run %+v", out.Folder)
	}
	var trs struct {
		Tracks []TrackView[trackSlot] `json:"tracks"`
	}
	_ = json.Unmarshal(do(t, "GET", at+"/tracks", "", 200), &trs)
	if trs.Tracks[0].Slots[0].State != "wanted" {
		t.Fatalf("a dry run linked a file: %+v", trs.Tracks[0].Slots[0])
	}
	do(t, "PUT", at, `{"folder":"Odd Name","dry_run":true,"keep_up_to_date":true}`, 400)
	do(t, "PUT", at, `{"dry_run":true}`, 400)
	do(t, "PUT", at, `{"folder":"../x"}`, 400)
	do(t, "PUT", at, `{"folder":"No Such Folder"}`, 400)

	var done struct {
		Album  library.AlbumSummary    `json:"album"`
		Folder library.AlbumFolderLink `json:"folder"`
	}
	_ = json.Unmarshal(do(t, "PUT", at, `{"folder":"Odd Name"}`, 200), &done)
	if done.Folder.DryRun || done.Folder.Files != 2 || done.Folder.Linked != 2 || len(done.Folder.Unknown) != 0 || done.Album.ID != album {
		t.Fatalf("link %+v", done)
	}
	_ = json.Unmarshal(do(t, "PUT", at, `{"folder":"Odd Name","dry_run":true}`, 200), &out)
	if out.Folder.Linked != 0 || len(out.Folder.Unknown) != 2 {
		t.Fatalf("dry run after linking %+v", out.Folder)
	}
}
