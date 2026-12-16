package requests

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

type redirectTrip func(*http.Request) *http.Response

func (f redirectTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

// A Plex watchlist call carries a person's Plex token, so a redirect is
// followed only on the same host and scheme.
func TestWatchlistRedirectKeepsTokenOnOneServer(t *testing.T) {
	const start = "https://discover.provider.plex.tv/a"
	for to, follow := range map[string]bool{
		"/b":                                       true,
		"https://DISCOVER.provider.plex.tv/b":      true,
		"http://discover.provider.plex.tv/b":       false,
		"https://plex.tv/b":                        false,
		"//elsewhere.example/b":                    false,
		"https://discover.provider.plex.tv:8443/b": false,
	} {
		var seen []string
		c := (&Watchlists{}).client()
		c.Transport = redirectTrip(func(r *http.Request) *http.Response {
			seen = append(seen, r.URL.String()+" sent "+r.Header.Get("X-Plex-Token"))
			res := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody, Request: r}
			if len(seen) == 1 {
				res.StatusCode = http.StatusFound
				res.Header.Set("Location", to)
			}
			return res
		})
		_, err := (&Watchlists{HTTP: c}).send(context.Background(), http.MethodGet, start, "secret", nil, "application/json", "redirect", to)
		if follow && (err != nil || len(seen) != 2 || !strings.HasSuffix(seen[1], " sent secret")) {
			t.Errorf("%s should be followed with the token: %v %v", to, seen, err)
		}
		if !follow && (err == nil || len(seen) != 1) {
			t.Errorf("%s must not be followed: %v %v", to, seen, err)
		}
	}
}
