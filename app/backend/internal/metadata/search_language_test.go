package metadata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInteractiveSearchLanguage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := "The Invite"
		switch lang := r.URL.Query().Get("language"); lang {
		case "fr-FR":
			name = "L'Invitation"
		case "":
		default:
			t.Errorf("unexpected language %q", lang)
		}
		json.NewEncoder(w).Encode(map[string]any{"results": []any{map[string]any{"id": 950028, "title": name, "name": name}}})
	}))
	defer srv.Close()
	p := newTMDB(srv, fakeCred)
	for _, tc := range []struct{ lang, want string }{{"fr", "L'Invitation"}, {"en", "The Invite"}, {"fr", "L'Invitation"}} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("X-HolyArrs-Language", tc.lang)
		ctx := SearchContext(context.Background(), req)
		for _, query := range []string{"L'Invitation", "The Invite"} {
			ms, err := p.Search(ctx, query, 0)
			if err != nil || len(ms) != 1 || ms[0].Name != tc.want || ms[0].IDs["tmdb"] != "950028" {
				t.Fatalf("movies %s %s: %+v %v", tc.lang, query, ms, err)
			}
			ss, err := p.SearchShows(ctx, query)
			if err != nil || len(ss) != 1 || ss[0].Name != tc.want || ss[0].IDs["tmdb"] != "950028" {
				t.Fatalf("shows %s %s: %+v %v", tc.lang, query, ss, err)
			}
		}
	}
}
