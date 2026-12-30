package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestSiteFactsCoverEverySite(t *testing.T) {
	facts := siteFacts()
	for _, s := range Sites() {
		if facts[s.ID].About == "" {
			t.Errorf("%s has no description", s.ID)
		}
	}
}

// A card says it is experimental with its first word, since released versions
// refuse a card with a key they don't know.
func TestCardAbout(t *testing.T) {
	for line, want := range map[string]SiteFacts{
		"Experimental. Private tracker for movies, shows and music.":              {About: "Private tracker for movies, shows and music.", Experimental: true},
		"Private tracker for movies, shows and music. Needs your browser cookie.": {About: "Private tracker for movies, shows and music."},
		"Private tracker for movies, shows and music.":                            {About: "Private tracker for movies, shows and music."},
		"Experimental films from everywhere.":                                     {About: "Experimental films from everywhere."},
	} {
		if about, experimental := cardAbout(line); about != want.About || experimental != want.Experimental {
			t.Errorf("%q: %q, %v", line, about, experimental)
		}
	}
	facts := siteFacts()
	if !facts["immortalseed"].Experimental || !facts["hd-space"].Experimental || facts["torrentday"].Experimental || facts["torrentday"].About != facts["immortalseed"].About {
		t.Fatalf("immortalseed %+v, torrentday %+v", facts["immortalseed"], facts["torrentday"])
	}
}

func TestSiteStatusesReadOnceAndKeepLastGood(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"nyaa":{"ok":true,"code":200,"at":"2026-12-14T12:00:00Z"}}`))
	}))
	defer srv.Close()
	old := statusURL
	statusURL = srv.URL
	siteStatusCache.at, siteStatusCache.data = time.Time{}, nil
	defer func() { statusURL = old; siteStatusCache.at, siteStatusCache.data = time.Time{}, nil }()

	came := make(chan struct{}, 4)
	changed := func() { came <- struct{}{} }
	if got := siteStatuses(context.Background(), changed); got != nil {
		t.Fatalf("the first answer waited for the read: %+v", got)
	}
	select {
	case <-came:
	case <-time.After(10 * time.Second):
		t.Fatal("open pages were not told of the results")
	}
	if got := siteStatuses(context.Background(), changed); !got["nyaa"].OK || got["nyaa"].Code != 200 {
		t.Fatalf("got %+v", got)
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("fetched %d times, want 1", n)
	}
}
