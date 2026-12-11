package library

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// A caller that turns on one deleted-file switch of a kind, and leaves the
// other out, moves the choice over instead of getting an error.
func TestPutFileRulesMovesDeletedChoice(t *testing.T) {
	s := open(t)
	h := &OrganiseHandlers{Store: s}
	ctx := context.Background()
	start := importer.DefaultFileRules()
	start.LookAgainDeletedMovies, start.UnkeepDeletedEpisodes = true, true
	if err := importer.SaveFileRules(ctx, s, start, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body                     string
		movieStop, movieLook     bool
		episodeStop, episodeLook bool
	}{
		{`{"unkeep_deleted_movies": true}`, true, false, true, false},
		{`{"look_again_deleted_episodes": true}`, true, false, false, true},
		{`{"look_again_deleted_movies": true, "unkeep_deleted_movies": false}`, false, true, false, true},
		{`{"look_again_deleted_movies": false}`, false, false, false, true},
	} {
		w := httptest.NewRecorder()
		h.putFileRules(w, httptest.NewRequest(http.MethodPut, "/api/v1/settings/files", strings.NewReader(tc.body)))
		got, _ := importer.ReadFileRules(ctx, s.Read())
		if w.Code != http.StatusOK || got.UnkeepDeletedMovies != tc.movieStop || got.LookAgainDeletedMovies != tc.movieLook ||
			got.UnkeepDeletedEpisodes != tc.episodeStop || got.LookAgainDeletedEpisodes != tc.episodeLook {
			t.Fatalf("%s: %d %s, rules %+v", tc.body, w.Code, w.Body, got)
		}
	}
}
