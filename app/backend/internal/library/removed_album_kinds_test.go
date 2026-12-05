package library

import (
	"context"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"testing"
)

// A removed album stays out when the artist's album kinds are saved again
// with new albums left unwanted (the music defaults path).
func TestRemovedAlbumStaysOutWhenKindsAreApplied(t *testing.T) {
	ctx := context.Background()
	svc, _, id := adoptedLabBand(t)
	album := partOf(t, svc, id, rgOld)
	if _, err := svc.RemoveEpisodes(ctx, id, RemoveScope{AlbumID: &album}, RemoveChoice{}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	all := MainAlbumKinds
	if _, _, err := svc.setArtistChoices(ctx, id, ArtistChoices{AlbumTypes: all}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	if got := albumsOf(t, svc.Store, id)[rgOld]; got.Included {
		t.Fatalf("removed album came back: %+v", got)
	}
}
