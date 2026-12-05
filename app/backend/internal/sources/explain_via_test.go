package sources

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A Source that searches through Prowlarr or Jackett names that app when it cannot be reached.
func TestExplainViaNamesTheBridge(t *testing.T) {
	down := errors.New("dial tcp 192.168.1.36:9696: connect: connection refused")
	for addr, want := range map[string]string{
		"http://192.168.1.36:9696/12/api":                             "Prowlarr isn't answering",
		"http://192.168.1.36:9696/12":                                 "Prowlarr isn't answering",
		"http://jackett:9117/api/v2.0/indexers/nyaa/results/torznab/": "Jackett isn't answering",
		"https://indexer.example/api":                                 "Nothing answers on that port.",
	} {
		if got := ExplainVia(addr, down, nil); !strings.HasPrefix(got, want) {
			t.Errorf("%s: got %q, want it to start %q", addr, got, want)
		}
	}
}

func TestProbeDialKeepsTheSourceWay(t *testing.T) {
	if ProbeDial(domain.Source{ProxyURL: "http://proxy:3128"}) != nil {
		t.Fatal("a Source behind a proxy must not be probed directly")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if c, err := ProbeDial(domain.Source{})(context.Background(), "tcp", ln.Addr().String()); err == nil {
		c.Close()
		t.Fatal("the probe reached this machine without the local network allowed")
	}
	c, err := ProbeDial(domain.Source{AllowLocal: true})(context.Background(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("local network allowed: %v", err)
	}
	c.Close()
}

// Prowlarr's or Jackett's main address as a Torznab Source says which address to use instead.
func TestExplainMainAddressOfBridgeApp(t *testing.T) {
	html := errors.New("the answer is not valid XML: invalid character '<'")
	for addr, want := range map[string]string{
		"http://192.168.1.250:9696/":    "That is Prowlarr's main address",
		"http://172.20.0.1:9696":        "That is Prowlarr's main address",
		"http://172.20.0.1:9696/api":    "That is Prowlarr's main address",
		"http://jackett:9117/":          "That is Jackett's main address",
		"http://192.168.1.250:9696/5":   "Another app answered",
		"https://indexer.example:443/":  "Another app answered",
		"http://host:9696/prowlarr/api": "Another app answered",
	} {
		if got := ExplainVia(addr, html, nil); !strings.HasPrefix(got, want) {
			t.Errorf("%s: got %q, want it to start %q", addr, got, want)
		}
	}
}

// A bare website address (1337x and the like) is a web page, not a feed: say so
// and point to Prowlarr or Jackett, not "check the port".
func TestExplainWebsiteAddressIsNotAFeed(t *testing.T) {
	html := errors.New("the answer is not valid XML: invalid character '<'")
	for addr, want := range map[string]string{
		"https://1337x.to":             "That address is a website's own page",
		"https://1337x.to/":            "That address is a website's own page",
		"http://www.1337x.to":          "That address is a website's own page",
		"https://1337x.to/api":         "Another app answered",
		"https://1337x.to/search/x/1/": "That address is a website's own page",
		"https://1337x.to/rss.xml":     "Another app answered",
		"https://nzb.example/api":      "Another app answered",
		"https://prowlarr.example/5":   "Another app answered",
		"http://192.168.1.250:8080":    "Another app answered",
		"http://192.168.1.250":         "Another app answered",
		"https://indexer.example:443/": "Another app answered",
		"http://nas:8080":              "Another app answered",
	} {
		if got := ExplainVia(addr, html, nil); !strings.HasPrefix(got, want) {
			t.Errorf("%s: got %q, want it to start %q", addr, got, want)
		}
	}
}

// The errors a website really gives, straight or through the bot-check plugin,
// all get the website words, not "check the port".
func TestExplainWebsiteRealErrors(t *testing.T) {
	for _, err := range []error{
		&Error{Kind: KindBroken, Msg: "caps are not valid XML: a web page answered"},
		&Error{Kind: KindBroken, Msg: "404 Not Found (through the bot-check plugin)"},
		&Error{Kind: KindBroken, Msg: "results are not valid XML: expected element type <rss> but have <html>"},
	} {
		if got := ExplainVia("https://1337x.to", err, nil); !strings.HasPrefix(got, "That address is a website's own page") {
			t.Errorf("%v: got %q", err, got)
		}
	}
}

// A 404 at a page path keeps the path words; only a bare site name is a website.
func TestExplainWebsiteNotFound(t *testing.T) {
	nf := &Error{Kind: KindBroken, Msg: "404 Not Found"}
	if got := ExplainVia("https://1337x.to/", nf, nil); !strings.HasPrefix(got, "That address is a website's own page") {
		t.Errorf("bare site 404: got %q", got)
	}
	if got := ExplainVia("https://indexer.example/newznab/api", nf, nil); strings.HasPrefix(got, "That address is a website's own page") {
		t.Errorf("feed path 404 must keep the path words: got %q", got)
	}
}
