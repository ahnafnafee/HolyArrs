package accounts

import (
	"strings"
	"testing"
)

// route: GET /api/v1/my/calendar-feed
// route: POST /api/v1/my/calendar-feed
// route: DELETE /api/v1/my/calendar-feed
// A member makes, sees and removes their own calendar link; a full API key
// cannot make one.
func TestCalendarLinkIsOwnAndFromABrowser(t *testing.T) {
	f := gated(t, Options{})
	own := ownerOf(t, f)
	ana := join(t, f, invite(t, f, own, `{}`), "ana")
	if resp, out := ana.do(t, f, "POST", "/api/v1/my/calendar-feed", "{}"); resp.StatusCode != 201 || !strings.Contains(string(out), keyPrefix) {
		t.Fatalf("make: %d %s", resp.StatusCode, out)
	}
	for p, want := range map[*person]string{&ana: `"on":true`, &own: `"on":false`} {
		if _, out := p.do(t, f, "GET", "/api/v1/my/calendar-feed", ""); !strings.Contains(string(out), want) {
			t.Errorf("status: %s, want %s", out, want)
		}
	}
	_, tok := newAppToken(t, f, own, "TV")
	if c := appCall(t, f, tok, "POST", "/api/v1/my/calendar-feed"); c != 403 {
		t.Errorf("app token made a link: %d", c)
	}
	if resp, out := ana.do(t, f, "DELETE", "/api/v1/my/calendar-feed", ""); resp.StatusCode != 204 {
		t.Fatalf("remove: %d %s", resp.StatusCode, out)
	}
}
