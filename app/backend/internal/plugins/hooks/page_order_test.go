package hooks

import (
	"net/http"
	"strings"
	"testing"
)

// A plugin's pages keep the order it registered them in, so the card's Open
// button (the first page of the plugin) is the page the plugin listed first.
func TestPagesKeepRegisteredOrder(t *testing.T) {
	g := newRig(t, map[string][]string{"art": {"pages.add"}})
	body := `[{"id":"status","title":"Status","file":"s.html"},{"id":"check","title":"Check","file":"c.html","on_titles":["movie"]}]`
	if w := g.do(plug("art"), "PUT", "/api/v1/plugin-hooks/pages", body); w.Code != http.StatusNoContent {
		t.Fatal(w.Code, w.Body)
	}
	w := g.do(owner, "GET", "/api/v1/plugin-pages", "")
	s := w.Body.String()
	if a, b := strings.Index(s, `"id":"status"`), strings.Index(s, `"id":"check"`); a < 0 || b < 0 || a > b {
		t.Fatalf("order: %s", s)
	}
}
