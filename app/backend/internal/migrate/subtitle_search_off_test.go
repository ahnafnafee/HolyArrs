package migrate

import (
	"context"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles"
)

// Bazarr with Sonarr switched off searches nothing for shows: the import turns
// subtitle search off for shows, leaves movies on, and undo turns it back on.
func TestBazarrSonarrOffTurnsShowSearchOff(t *testing.T) {
	l := newMoveLabWith(t, func(_, bazarr, _ *Snapshot) {
		bazarr.Subtitles.Defaults = map[string]any{"use_sonarr": "False", "use_radarr": true}
	})
	ctx := context.Background()
	mv := l.move(t, Choices{})
	if mv.State != "done" {
		t.Fatalf("move %s", mv.State)
	}
	if s := subtitles.ReadSettings(ctx, l.st.Read()); s.SearchShows || !s.SearchMovies {
		t.Fatalf("after import: movies %v shows %v", s.SearchMovies, s.SearchShows)
	}
	l.undo(t, mv.ID)
	if s := subtitles.ReadSettings(ctx, l.st.Read()); !s.SearchShows || !s.SearchMovies {
		t.Fatalf("after undo: movies %v shows %v", s.SearchMovies, s.SearchShows)
	}
	for _, x := range []any{false, "False", "0", 0.0} {
		if !isOff(x) {
			t.Errorf("%v reads as on", x)
		}
	}
	for _, x := range []any{true, "True", "1", nil, "odd"} {
		if isOff(x) {
			t.Errorf("%v reads as off", x)
		}
	}
}
