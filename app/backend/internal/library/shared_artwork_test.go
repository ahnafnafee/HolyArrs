package library

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A media server's picture is shown, and a pinned one survives a metadata
// refresh until the pin goes.
func TestServerPictureSurvivesRefresh(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	var id int64
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		ti := &mediafiles.Title{Kind: "movie", PosterURL: "https://image.tmdb.org/t/p/w342/old.jpg", GateDriver: "none", Name: "Dune", SortName: "dune", Aliases: []string{}, SourceIDs: map[string]string{},
			MetadataSource: "local", NewPartsPolicy: "all", ReleaseGate: "released", MusicTypes: []string{}, WhyAdded: "by_hand",
			Artwork: []string{}, Status: "released", State: "active"}
		_, err := database.Insert(tx, "titles", ti, domain.System)
		id = ti.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: s, Now: func() time.Time { return now }, Artwork: &ArtworkCache{Dir: t.TempDir()}}
	poster, err := svc.SetServerPicture(ctx, id, "poster", pngOf(t, 300, 450), domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var pu string
	_ = s.Read().QueryRow("SELECT poster_url FROM titles WHERE id = ?", id).Scan(&pu)
	if pu != "" {
		t.Fatalf("poster_url still names the old poster: %q", pu)
	}
	wide, err := svc.SetServerPicture(ctx, id, "backdrop", pngOf(t, 800, 450), domain.System)
	if err != nil {
		t.Fatal(err)
	}
	for kind, name := range map[string]string{"poster": poster, "backdrop": wide} {
		mark, read, err := svc.TitlePicture(ctx, id, kind)
		if err != nil || mark != name {
			t.Fatalf("%s: %q %v", kind, mark, err)
		}
		if pic, err := read(ctx); err != nil || len(pic) == 0 {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("INSERT INTO media_servers (name, kind, url, created_at, updated_at, created_by, updated_by) VALUES ('p', 'plex', 'http://x', '', '', '', '')"); err != nil {
			return err
		}
		for kind, name := range map[string]string{"poster": poster, "backdrop": wide} {
			if _, err := tx.Exec("INSERT INTO media_artwork (media_server_id, rating_key, kind, title_id, mark, name, pinned, updated_at) SELECT id, '1', ?, ?, 'm', ?, 1, '' FROM media_servers", kind, id, name); err != nil {
				return err
			}
		}
		_, err := tx.Exec("UPDATE titles SET backdrop = 'https://image.tmdb.org/t/p/w1280/new.jpg' WHERE id = ?", id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	svc.CachePoster(ctx, id, "https://image.tmdb.org/t/p/w342/new.jpg", domain.System)
	for kind, name := range map[string]string{"poster": poster, "backdrop": wide} {
		if mark, _, _ := svc.TitlePicture(ctx, id, kind); mark != name {
			t.Fatalf("%s was replaced: %q", kind, mark)
		}
	}
	// Plex's next picture replaces the pinned one.
	next, err := svc.SetServerPicture(ctx, id, "backdrop", pngOf(t, 900, 500), domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if mark, _, _ := svc.TitlePicture(ctx, id, "backdrop"); mark != next {
		t.Fatalf("new background not shown: %q", mark)
	}
}
