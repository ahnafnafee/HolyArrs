package subtitles

import (
	"strings"
	"testing"
)

func TestOriginNonASCIIHost(t *testing.T) {
	if originOf("https://api.opensubtİtles.com") == originOf("https://api.opensubtitles.com") {
		t.Fatal("a non-ASCII host matched the saved ASCII host")
	}
	in := SiteInput{Kind: "podnapisi", URL: "https://www.podnapİsi.net"}
	if _, err := in.check(); err == nil || !strings.Contains(err.Error(), "xn--") {
		t.Fatalf("got %v", err)
	}
	in = SiteInput{Kind: "podnapisi", URL: "https://www.podnapisi.net"}
	if _, err := in.check(); err != nil {
		t.Fatal(err)
	}
}
