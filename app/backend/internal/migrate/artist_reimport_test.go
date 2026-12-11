package migrate

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An artist already in Lidarr's folder counts as here when its stored
// MusicBrainz id is the merged one (#1552).
func TestArtistHereByItsFolder(t *testing.T) {
	l := newMoveLab(t)
	ctx := context.Background()
	dir := t.TempDir()
	lf, err := library.AddFolder(ctx, l.st, library.FolderInput{Path: dir, Kind: "music", Label: "Music"}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	err = l.st.Write(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = database.Insert(tx, "titles", &mediafiles.Title{Kind: "artist", Name: "Artist", SortName: "artist", Aliases: []string{},
			SourceIDs: map[string]string{"musicbrainz": "a0000000-0000-0000-0000-000000000002"}, MetadataSource: "musicbrainz",
			NewPartsPolicy: "all", ReleaseGate: "released", MusicTypes: []string{}, MusicSecondary: []string{}, MusicStatuses: []string{},
			WhyAdded: "import", Artwork: []string{}, Status: "running", State: "active", GateDriver: "none"}, domain.System)
		if err != nil {
			return err
		}
		var rules int64
		if err := tx.QueryRow("SELECT id FROM pick_rules LIMIT 1").Scan(&rules); err != nil {
			return err
		}
		_, err = database.Insert(tx, "versions", &mediafiles.Version{TitleID: id, Label: "Main", PickRulesID: rules, LibraryFolderID: lf.ID, FolderName: "Artist", IsMain: true}, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	r := &run{m: l.mv, ctx: ctx}
	plan := &TitlePlan{Kind: "artist", ID: "mbid:a0000000-0000-0000-0000-000000000001", Library: filepath.ToSlash(lf.Path), Folder: "Artist"}
	if got := r.titleHere(plan); got != id {
		t.Fatalf("titleHere = %d, want %d", got, id)
	}
	plan.Folder = "Someone Else"
	if got := r.titleHere(plan); got != 0 {
		t.Fatalf("another folder matched %d", got)
	}
}
