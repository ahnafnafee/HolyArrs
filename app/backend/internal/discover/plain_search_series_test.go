package discover

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// seriesProvider is a film series with one movie for each rating.
type seriesProvider struct {
	*metadata.Static
	metadata.ExploreLister
}

var seriesRatings = map[string]string{"1": "PG", "2": "R", "3": "PG-13", "4": ""}

func (seriesProvider) Rating(_ context.Context, _, id string) (string, error) {
	return seriesRatings[id], nil
}

func (seriesProvider) CollectionParts(context.Context, string) ([]metadata.DiscoverItem, error) {
	var out []metadata.DiscoverItem
	for _, id := range []string{"1", "2", "3", "4"} {
		out = append(out, metadata.DiscoverItem{TMDBID: id, Kind: "movie", Name: "Part " + id})
	}
	return out, nil
}

// TestPlainSearchSeriesParts: a series search lists the same parts as
// the series on a title page would for this account.
func TestPlainSearchSeriesParts(t *testing.T) {
	for _, c := range []struct {
		view metadata.View
		want []string
	}{
		{metadata.View{}, []string{"1", "2", "3", "4"}},
		{metadata.View{Max: "PG-13"}, []string{"1", "3"}},
		{metadata.View{Max: "PG"}, []string{"1"}},
		{metadata.View{Hidden: []string{"movies"}}, []string{}},
	} {
		s, err := database.Open(t.TempDir(), database.Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		p := seriesProvider{Static: &metadata.Static{Movies: []metadata.Movie{{
			Name: "Part One", IDs: map[string]string{"tmdb": "1"}, Rating: "PG",
			Collection: &metadata.MovieCollection{ID: "7"}, CollectionKnown: true,
		}}}}
		h := testHandlers(s, p)
		h.FillCardArt = func(*http.Request, []ItemView) {}
		h.QueueCardItems = func(context.Context, []engine.Item) {}
		h.KidMax = func(*http.Request) metadata.View { return c.view }
		h.CardFresh = func(context.Context, metadata.DiscoverItem, int64) (*engine.Fresh, error) { return nil, nil }
		rec := httptest.NewRecorder()
		h.plainSearch(rec, httptest.NewRequest(http.MethodGet, "/api/v1/search?q=Part+One+collection", nil))
		var body struct {
			More []ItemView `json:"more"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, v := range body.More {
			got = append(got, v.TMDBID)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("view %+v: more = %v, want %v (%s)", c.view, got, c.want, rec.Body)
		}
	}
}
