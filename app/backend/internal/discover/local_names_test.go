package discover

import (
	"context"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// Home and Calendar cards show Library names in the person's language; the
// user's own name, an artist and English stay as stored.
func TestLocalNamesForHomeAndCalendar(t *testing.T) {
	s := homeStore(t)
	f := homeFixture{t, s}
	m, _ := f.title("movie", "Seven")
	own, _ := f.title("movie", "My Own")
	art, _ := f.title("artist", "Band")
	f.exec(`UPDATE titles SET source_ids = json_object('tmdb', CAST(id AS TEXT)) WHERE id IN (?, ?)`, m.ID, own.ID)
	f.exec(`UPDATE titles SET custom_name = 'My Own' WHERE id = ?`, own.ID)
	h := testHandlers(s, &batchSpanishText{spanishText: spanishText{metadata.Lab()}})
	r := httptest.NewRequest("GET", "/api/v1/home", nil)
	r.Header.Set("X-HolyArrs-Language", "es")
	cards := []HomeCard{{Kind: "movie", TitleID: m.ID, Name: "Seven"}, {Kind: "movie", TitleID: own.ID, Name: "My Own"}, {Kind: "artist", TitleID: art.ID, Name: "Band"}}
	h.homeNames(r, cards)
	if cards[0].Name == "Seven" || cards[1].Name != "My Own" || cards[2].Name != "Band" {
		t.Fatalf("es names: %+v", cards)
	}
	en := []HomeCard{{Kind: "movie", TitleID: m.ID, Name: "Seven"}}
	h.homeNames(httptest.NewRequest("GET", "/api/v1/home", nil), en)
	if en[0].Name != "Seven" {
		t.Fatalf("English changed: %q", en[0].Name)
	}
}

// A because row names its seed in the person's language (#2053); English, a
// name the user set and a name that shows up twice stay as built.
func TestBecauseRowSeedInPersonsLanguage(t *testing.T) {
	s := homeStore(t)
	f := homeFixture{t, s}
	own, _ := f.title("movie", "My Own")
	f.exec(`UPDATE titles SET source_ids = '{"tmdb":"9"}', custom_name = name WHERE id = ?`, own.ID)
	h := testHandlers(s, &batchSpanishText{spanishText: spanishText{metadata.Lab()}})
	h.CardFresh = func(context.Context, metadata.DiscoverItem, int64) (*engine.Fresh, error) { return nil, nil }
	rows := []engine.Row{
		{Type: engine.TypeBecauseHave, Seed: "movie:7", SeedName: "Seven", Title: "Because you have Seven"},
		{Type: engine.TypeBecauseHave, Seed: "movie:9", SeedName: "My Own", Title: "Because you have My Own"},
		{Type: engine.TypeBecauseHave, Seed: "movie:8", SeedName: "Up", Title: "Up next after Up"},
		{Type: engine.TypeTrending, Title: "Trending this week"},
	}
	for i := range rows {
		for k := 0; k < 12; k++ {
			rows[i].Items = append(rows[i].Items, engine.Item{Kind: "movie", TMDBID: strconv.Itoa(1000 + k), Name: "M" + strconv.Itoa(k)})
		}
	}
	for lang, want := range map[string][]string{
		"es": {"Because you have Título 7", "Because you have My Own", "Up next after Up", "Trending this week"},
		"en": {"Because you have Seven", "Because you have My Own", "Up next after Up", "Trending this week"},
	} {
		r := httptest.NewRequest("GET", "/api/v1/explore/head", nil)
		r.Header.Set("X-HolyArrs-Language", lang)
		views, err := h.ExploreViews(r.Context(), r, rows)
		if err != nil || len(views) != len(want) {
			t.Fatalf("%s: %d views, %v", lang, len(views), err)
		}
		for i, w := range want {
			if views[i].Title != w {
				t.Errorf("%s: %q, want %q", lang, views[i].Title, w)
			}
		}
	}
}
