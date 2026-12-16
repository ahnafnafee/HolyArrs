package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSiteFactsCoverEverySite(t *testing.T) {
	facts := siteFacts()
	for _, s := range Sites {
		if facts[s.ID].About == "" {
			t.Errorf("%s has no description", s.ID)
		}
	}
}

func TestSiteStatusesReadOnceAndKeepLastGood(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"nyaa":{"ok":true,"code":200,"at":"2026-12-14T12:00:00Z"}}`))
	}))
	defer srv.Close()
	old := statusURL
	statusURL = srv.URL
	siteStatusCache.at, siteStatusCache.data = time.Time{}, nil
	defer func() { statusURL = old; siteStatusCache.at, siteStatusCache.data = time.Time{}, nil }()

	got := siteStatuses(context.Background())
	if !got["nyaa"].OK || got["nyaa"].Code != 200 {
		t.Fatalf("got %+v", got)
	}
	siteStatuses(context.Background())
	if calls != 1 {
		t.Fatalf("fetched %d times, want 1", calls)
	}
}
