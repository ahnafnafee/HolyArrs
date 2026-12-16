package importer

import (
	"context"
	"database/sql"
	"testing"
)

// A show whose own choice is no season folders gets its episodes straight
// in the show folder, whatever the naming setting says.
func TestShowImportFollowsTheShowsSeasonFolders(t *testing.T) {
	w := releaseWorld(t, "Copper.Valley.S01E01.1080p.WEB.H264-GRP", []int{1}, "Copper.Valley.S01E01.1080p.WEB.H264-GRP.mkv")
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET season_folders = 'off'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	runImport(t, w)
	if f, want := importedFile(t, w, 1), "Copper Valley (2025)/Copper Valley - S01E01 - The Mill 1080p WEB.mkv"; f.RelativePath != want {
		t.Fatalf("placed as %s, want %s", f.RelativePath, want)
	}
}
