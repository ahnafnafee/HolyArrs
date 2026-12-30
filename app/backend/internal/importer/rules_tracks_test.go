package importer

import (
	"context"
	"errors"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Deleted tracks are looked for again by default (as Lidarr with its switch
// off); the owner's choice is saved and read back, never both on.
func TestDeletedTracksRule(t *testing.T) {
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	r, err := ReadFileRules(ctx, st.Read())
	if err != nil || !r.LookAgainDeletedTracks || r.UnkeepDeletedTracks {
		t.Fatalf("default %+v %v", r, err)
	}
	r.UnkeepDeletedTracks = true
	if err := SaveFileRules(ctx, st, r, domain.System); !errors.Is(err, ErrDeleted) {
		t.Fatalf("both on saved: %v", err)
	}
	for _, c := range [][2]bool{{true, false}, {false, false}, {false, true}} {
		r.UnkeepDeletedTracks, r.LookAgainDeletedTracks = c[0], c[1]
		if err := SaveFileRules(ctx, st, r, domain.System); err != nil {
			t.Fatal(err)
		}
		got, err := ReadFileRules(ctx, st.Read())
		if err != nil || got.UnkeepDeletedTracks != c[0] || got.LookAgainDeletedTracks != c[1] || got.LookAgainDeletedMovies || got.UnkeepDeletedEpisodes {
			t.Fatalf("%v read back %+v %v", c, got, err)
		}
	}
}
