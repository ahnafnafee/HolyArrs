package sources

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckURLNonASCIIHost(t *testing.T) {
	if _, err := checkURL("http://prowlarİ:9696/1/api"); err == nil {
		t.Fatal("a non-ASCII host was accepted")
	}
	if _, err := checkURL("http://prowlar:9696/1/api"); err != nil {
		t.Fatal(err)
	}
}

func TestCheckURLSaysXN(t *testing.T) {
	if _, err := checkURL("http://prowlarİ:9696/1/api"); !errors.Is(err, ErrURL) || !strings.Contains(err.Error(), "xn--") {
		t.Fatalf("got %v", err)
	}
}
