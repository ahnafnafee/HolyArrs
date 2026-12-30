package requests

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Approving a request for a shorter edition switches the edition and removes
// no file; choosing it on the album page still does.
func TestApprovedEditionKeepsFiles(t *testing.T) {
	r := musicRig(t)
	ctx := context.Background()
	tracks := []metadata.Track{}
	names := []string{"01 - Song 1.mp3", "02 - Song 2.mp3", "03 - Song 3.mp3", "04 - Song 4.mp3"}
	for i, id := range []string{"1", "2", "3", "4"} {
		tracks = append(tracks, metadata.Track{ID: "t" + id, RecordingID: "rec" + id, Disc: 1, Number: i + 1, Position: i + 1, Name: "Song " + id, LengthMS: 200000})
	}
	four := metadata.Pressing{MBID: "20000000-0000-0000-0000-000000000004", Name: "First Light", Status: "official", Date: "2020", Formats: []string{"CD"}, Tracks: tracks}
	three := four
	three.MBID, three.Country, three.Tracks = "20000000-0000-0000-0000-000000000003", "XW", tracks[:3]
	r.svc.Library.Artists.(*fakeArtists).pressings = map[string][]metadata.Pressing{mFirst: {four, three}}
	rules, err := importer.ReadFileRules(ctx, r.st.Read())
	if err != nil {
		t.Fatal(err)
	}
	rules.DeleteAtOnce = true
	if err := importer.SaveFileRules(ctx, r.st, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	folders, err := database.Select[mediafiles.LibraryFolder](ctx, r.st.Read(), "library_folders", "kind = 'music'")
	if err != nil || len(folders) != 1 {
		t.Fatal(folders, err)
	}
	defs, err := library.ReadMusicDefaults(ctx, r.st.Read())
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := r.svc.Library.AddArtist(ctx, "mbid:"+mArtist, library.ArtistAddOptions{Albums: library.AlbumsAll, WhyAdded: "by_hand",
		NewAlbums: defs.NewAlbums, AlbumTypes: defs.AlbumTypes, SecondaryTypes: defs.SecondaryTypes, ReleaseStatuses: defs.ReleaseStatuses}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Library.RefreshArtist(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	var part int64
	var folder string
	if err := r.st.Read().QueryRow("SELECT p.id, v.folder_name FROM parts p JOIN versions v ON v.title_id = p.title_id AND v.is_main = 1 WHERE p.title_id = ? AND p.name = 'First Light'", id).Scan(&part, &folder); err != nil {
		t.Fatal(err)
	}
	if ok, err := r.svc.Library.ChooseEdition(ctx, part, four.MBID, domain.System); !ok || err != nil {
		t.Fatal(ok, err)
	}
	dir := filepath.Join(folders[0].Path, folder, "First Light (2020)")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range names {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("audio "+f), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.svc.Library.RescanTitle(ctx, id, domain.System); err != nil {
		t.Fatal(err)
	}
	linked := func() (n int) {
		if err := r.st.Read().QueryRow("SELECT count(*) FROM slots WHERE file_id IS NOT NULL").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	chosen := func() (mbid string) {
		if err := r.st.Read().QueryRow("SELECT mbid FROM pressings WHERE part_id = ? AND chosen = 1", part).Scan(&mbid); err != nil {
			t.Fatal(err)
		}
		return mbid
	}
	if n := linked(); n != 4 {
		t.Fatalf("linked %d, so the test proves nothing", n)
	}
	if err := r.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE parts SET keep_up_to_date = 0 WHERE title_id = ?", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	res, err := r.svc.AskArtistEditions(ctx, r.ana, "mbid:"+mArtist, []string{mFirst}, map[string]string{mFirst: three.MBID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Approve(ctx, res.Ask.ID, r.luis, ApproveOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := chosen(); got != three.MBID {
		t.Fatalf("edition %s", got)
	}
	for _, f := range names {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("approval removed %s: %v", f, err)
		}
	}
	if n := linked(); n != 4 {
		t.Fatalf("linked %d after approval", n)
	}

	if ok, err := r.svc.Library.ChooseEdition(ctx, part, three.MBID, domain.System); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err := os.Stat(filepath.Join(dir, names[3])); !os.IsNotExist(err) {
		t.Fatalf("choosing on the album page kept %s: %v", names[3], err)
	}
}
