package mediaservers

import (
	"errors"
	"strings"
	"testing"
)

func TestOriginNonASCIIHost(t *testing.T) {
	if originOf("http://jellyfİn:8096") == originOf("http://jellyfin:8096") {
		t.Fatal("a non-ASCII host matched the saved ASCII host")
	}
	if checkURL("http://jellyfİn:8096") == nil {
		t.Fatal("a non-ASCII host was accepted")
	}
	if checkURL("http://Jellyfin:8096") != nil {
		t.Fatal("plain address refused")
	}
}

func TestCheckURLSaysXN(t *testing.T) {
	if err := checkURL("http://jellyfİn:8096"); !errors.Is(err, ErrURL) || !strings.Contains(err.Error(), "xn--") {
		t.Fatalf("got %v", err)
	}
}
