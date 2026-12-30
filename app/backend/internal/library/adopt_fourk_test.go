package library

import (
	"context"
	"database/sql"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The second copy the defaults gave a title, still waiting for a file, is
// the one a folder of that title brings: it is not left beside it.
func TestAdoptTakesThePlaceOfAnEmptyCopy(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	other := addFolder(t, s)
	fourK := presetID(t, s, "4K")
	other.DefaultPickRules = &fourK
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE library_folders SET default_pick_rules_id = ? WHERE id = ?", fourK, other.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddVersion(ctx, s, id, VersionInput{Label: "4K", LibraryFolderID: lf.ID, PickRulesID: fourK}, nil, now, domain.System); err != nil {
		t.Fatal(err)
	}
	writeFile(t, other.Path+"/Dune 2160p/Dune 2160p.mkv", "video")
	c := AdoptCandidate{Folder: "Dune 2160p", Main: "Dune 2160p/Dune 2160p.mkv", Videos: listVideos(other.Path, "Dune 2160p")}
	AnotherVersion(ctx, s.Read(), &c, other, id, "movie")
	if c.Status != "version" || c.replaces == 0 {
		t.Fatalf("status %q replaces %d", c.Status, c.replaces)
	}
	if err := svc.AdoptVersion(ctx, other, id, "Dune 2160p", false, domain.System); err != nil {
		t.Fatal(err)
	}
	vs := versionsOf(t, s, id)
	if len(vs) != 2 || vs[1].FolderName != "Dune 2160p" {
		t.Fatalf("versions %+v", vs)
	}
}
