package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// keyCard is a site card with its own search that signs in with a key.
func keyCard(t *testing.T, format, signIn string) *cards.Card {
	t.Helper()
	c, err := cards.Parse([]byte(`{"format":` + format + `,"id":"keysite","name":"KeySite","about":"Test site that signs in by key.","languages":["en"],"kinds":["movie"],"private":true,
"addresses":["https://keysite.test"],"sign_in":` + signIn + `,"pacing":{"gap_ms":3000,"per_hour":60,"timeout_ms":30000},
"search":{"path":"/s?q={text}","headers":{"X-Api-Key":"{key}"}},"latest":{"path":"/s","headers":{"X-Api-Key":"{key}"}},
"reader":{"type":"json","items":"r","fields":{"title":"n","link":"/dl/{i}","id":"i"},"signed_out_if":["bad key"]},"maintainers":["test"]}`))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// A site that signs in with a key isn't called without one, and a refused key
// says so in the site's own word for it, whichever way the site refuses.
func TestKeyCardMissingAndRefused(t *testing.T) {
	t.Parallel()
	plain, named := keyCard(t, "1", `{"type":"key"}`), keyCard(t, "2", `{"type":"key","name":"API token"}`)
	const again = "; check it on the site and paste it again"
	for name, tc := range map[string]struct {
		card   *cards.Card
		key    string
		status int
		want   string
		hits   int32
	}{
		"no key":                   {plain, " \n", 200, "KeySite needs your API key", 0},
		"no key, own word":         {named, "", 200, "KeySite needs your API token", 0},
		"401":                      {plain, "oldsecret", 401, "KeySite refused your API key" + again, 1},
		"403, own word":            {named, "oldsecret", 403, "KeySite refused your API token" + again, 1},
		"refused in a 200 answer":  {plain, "oldsecret", 200, "KeySite refused your API key" + again, 1},
		"right key with a space":   {plain, " good ", 200, "", 1},
		"site down is not the key": {plain, "good", 500, "500 Internal Server Error", 1},
	} {
		for _, q := range []Query{{Title: "x"}, {feed: true}} {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				w.WriteHeader(tc.status)
				if r.Header.Get("X-Api-Key") != "good" {
					_, _ = w.Write([]byte(`{"error":"bad key"}`))
					return
				}
				_, _ = w.Write([]byte(`{"r":[{"n":"Some Movie 2020 1080p","i":"5"}]}`))
			}))
			c := New(Config{URL: srv.URL, Format: "site", Site: "keysite", Protocol: "torrent", AllowLocal: true, APIKey: tc.key})
			items, err := c.cardSearch(context.Background(), tc.card, srv.URL, q)
			srv.Close()
			if hits.Load() != tc.hits {
				t.Errorf("%s: called %d times, want %d", name, hits.Load(), tc.hits)
			}
			if tc.want == "" {
				if err != nil || len(items) != 1 {
					t.Errorf("%s: %v %v", name, items, err)
				}
				continue
			}
			var se *Error
			if !errors.As(err, &se) || se.Msg != tc.want || (se.Kind == KindLoginRefused) != (tc.status != 500) || strings.Contains(err.Error(), "oldsecret") {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}
