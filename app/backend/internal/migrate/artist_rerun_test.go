package migrate

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

type mergingArtist struct {
	metadata.ArtistProvider
	mbid *string
}

func (a mergingArtist) Artist(context.Context, string) (metadata.Artist, error) {
	return metadata.Artist{MBID: *a.mbid, Name: "Artist", Albums: []metadata.Album{}}, nil
}

// A Lidarr import run again and again keeps one row per artist: after the
// artist was deleted, and after MusicBrainz merged its id (#1552).
func TestLidarrImportRunAgainKeepsOneArtist(t *testing.T) {
	const old, merged = "a0000000-0000-0000-0000-000000000001", "a0000000-0000-0000-0000-000000000002"
	l := newMoveLab(t)
	ctx := context.Background()
	lf, err := library.AddFolder(ctx, l.st, library.FolderInput{Path: t.TempDir(), Kind: "music", Label: "Music"}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	answer := old
	l.mv.Library.Artists = mergingArtist{mbid: &answer}
	p := &Plan{Groups: []Group{{Name: "titles", Items: []Item{{Key: "title:artist:1", Name: "Artist",
		Title: &TitlePlan{Kind: "artist", ID: "mbid:" + old, Library: filepath.ToSlash(lf.Path), Folder: "Artist", KeepUpToDate: true}}}}}}
	move := int64(0)
	runIt := func(want string) {
		t.Helper()
		move++
		if err := l.st.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("INSERT INTO moves (created_at, owner_id, state) VALUES ('2026-01-01T00:00:00Z', 1, 'running')")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		rep := l.mv.run(ctx, move, p, false, domain.Actor{Kind: "user", ID: 1}, nil, nil)
		got := rep.Lines[len(rep.Lines)-1]
		if got.Result != want {
			t.Fatalf("run %d: %s %s, want %s", move, got.Result, got.Detail, want)
		}
		if n := l.count(t, "SELECT count(*) FROM titles WHERE kind = 'artist'"); n != 1 {
			t.Fatalf("run %d: %d artist rows", move, n)
		}
	}
	runIt(ResCreated)
	runIt(ResAlready)
	id := l.count(t, "SELECT id FROM titles WHERE kind = 'artist'")
	if _, err := l.mv.Library.Remove(ctx, int64(id), library.RemoveChoice{}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	runIt(ResCreated)
	answer = merged
	if _, err := l.mv.Library.RefreshArtist(ctx, int64(id), domain.System, nil); err != nil {
		t.Fatal(err)
	}
	answer = old
	runIt(ResAlready)
}
