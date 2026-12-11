package requests

import (
	"context"
	"slices"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Request Alerts carry what the poster is found by, and who asked.
func TestRequestAlertsCarryPictureAndAskers(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	res, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	r.svc.Wait()
	if m := r.fake.last(); m.TitleID != 0 || len(m.AskedBy) != 0 || m.Poster != res.Ask.Poster {
		t.Fatalf("waiting %+v", m)
	}
	got, err := r.svc.Approve(ctx, res.Ask.ID, r.luis, ApproveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r.svc.Wait()
	if m := r.fake.last(); got.TitleID == nil || m.TitleID != *got.TitleID || !slices.Equal(m.AskedBy, []string{"ana"}) {
		t.Fatalf("approved %+v", m)
	}

	m := askMessage(domain.Ask{Kind: "artist", SourceIDs: map[string]string{"musicbrainz": "artist-id"},
		Albums: []domain.AskAlbum{{MBID: "album-id"}}}, "m", "s", "t")
	if m.ArtistMBID != "artist-id" || m.AlbumMBID != "album-id" {
		t.Fatalf("artist %+v", m)
	}
}
