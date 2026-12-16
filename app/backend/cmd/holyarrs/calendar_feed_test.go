package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// fetchFeed reads a calendar link as a calendar app does: no cookie, no header.
func fetchFeed(t *testing.T, url string, want int) string {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		t.Fatalf("GET %s: %d, want %d: %s", url, res.StatusCode, want, b)
	}
	return string(b)
}

// route: GET /api/v1/calendar.ics
// route: GET /api/v1/my/calendar-feed
// route: POST /api/v1/my/calendar-feed
// route: DELETE /api/v1/my/calendar-feed
// A person's calendar link reads the feed and nothing else, follows their Kid
// limit, and stops when it is replaced or removed.
func TestCalendarLink(t *testing.T) {
	t.Parallel()
	k := newKidRig(t)
	var made struct{ Key, Path string }
	_ = json.Unmarshal(k.kai.call("POST", "/api/v1/my/calendar-feed", "", 201), &made)
	feed := k.srv.URL + made.Path + "?key=" + made.Key
	b := fetchFeed(t, feed, 200)
	if !strings.HasPrefix(b, "BEGIN:VCALENDAR\r\n") || !strings.Contains(b, "DTSTART;VALUE=DATE:") || !strings.Contains(b, "Gentle Meadow") {
		t.Fatalf("feed: %s", b)
	}
	if hit := mentionsBlocked(b); hit != "" {
		t.Fatalf("kid feed shows %s: %s", hit, b)
	}
	// The key reaches nothing else, in the address or in a header.
	fetchFeed(t, k.srv.URL+"/api/v1/calendar?key="+made.Key, 401)
	for _, path := range []string{"/api/v1/calendar", "/api/v1/titles", "/api/v1/auth/me"} {
		req, _ := http.NewRequest("GET", k.srv.URL+path, nil)
		req.Header.Set("X-Api-Key", made.Key)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Errorf("%s with the calendar key: %d", path, res.StatusCode)
		}
	}
	// A stronger key may not travel in the address.
	var full struct{ Key string }
	_ = json.Unmarshal(k.owner.call("POST", "/api/v1/auth/keys", `{"label":"x","scopes":["read"]}`, 201), &full)
	fetchFeed(t, k.srv.URL+made.Path+"?key="+full.Key, 401)
	fetchFeed(t, k.srv.URL+made.Path+"?key=hak_nope", 401)
	fetchFeed(t, k.srv.URL+made.Path+"?key=", 401)
	// A new link ends the old one; removing ends the new one.
	var next struct{ Key string }
	_ = json.Unmarshal(k.kai.call("POST", "/api/v1/my/calendar-feed", "", 201), &next)
	fetchFeed(t, feed, 401)
	fetchFeed(t, k.srv.URL+made.Path+"?key="+next.Key, 200)
	k.kai.call("DELETE", "/api/v1/my/calendar-feed", "", 204)
	fetchFeed(t, k.srv.URL+made.Path+"?key="+next.Key, 401)
	if got := string(k.kai.call("GET", "/api/v1/my/calendar-feed", "", 200)); !strings.Contains(got, `"on":false`) {
		t.Fatalf("after removing: %s", got)
	}
}
