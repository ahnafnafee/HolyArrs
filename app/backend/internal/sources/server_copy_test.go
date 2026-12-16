package sources

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A Slot with no File is judged against the media server's copy only for a
// Title added to get better copies.
func TestSlotWithoutFileUsesServerCopyWhenUpgrading(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()
	err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO media_servers(created_at, created_by, updated_at, updated_by, name, kind, url, enabled)
			VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'Debrid', 'plex', 'http://plex', 1)`); err != nil {
			return err
		}
		return mediafiles.ReplaceServerCopies(tx, 1, []mediafiles.ServerCopyRow{{Kind: "movie", Ref: "tmdb:5",
			Copy: mediafiles.ServerCopy{Name: "Film.2020.720p.HDTV", MediaInfo: map[string]any{"resolution": "720p"}}}})
	})
	if err != nil {
		t.Fatal(err)
	}
	rules, err := mediafiles.DefaultRules(ctx, s.Read(), "movie")
	if err != nil {
		t.Fatal(err)
	}
	ti := mediafiles.Title{Kind: "movie", SourceIDs: map[string]string{"tmdb": "5"}}
	pr := mediafiles.PickRules{Body: rules}
	if cur, has := currentOfFile(ctx, s.Read(), ti, mediafiles.Slot{}, pr); cur != nil || has {
		t.Fatalf("an unmarked title has a current copy: %+v %v", cur, has)
	}
	err = s.Write(ctx, func(tx *sql.Tx) error {
		film := &mediafiles.Title{Kind: "movie", Name: "Film", SortName: "film", MetadataSource: "local", NewPartsPolicy: "all", ReleaseGate: "released",
			GateDriver: "none", WhyAdded: "by_hand", Status: "released", State: "active", SourceIDs: ti.SourceIDs, Aliases: []string{}, MusicTypes: []string{}, Artwork: []string{}}
		if _, err := database.Insert(tx, "titles", film, domain.System); err != nil {
			return err
		}
		ti.ID = film.ID
		return mediafiles.SetUpgradeOverServer(tx, ti.ID)
	})
	if err != nil {
		t.Fatal(err)
	}
	cur, has := currentOfFile(ctx, s.Read(), ti, mediafiles.Slot{}, pr)
	if cur == nil || cur.Step == "" || has {
		t.Fatalf("current: %+v %v", cur, has)
	}
}
