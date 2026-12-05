package secretsfile

import (
	"strings"
	"testing"
)

func TestHostOfNonASCIIHost(t *testing.T) {
	if hostOf("http://jackİtt:9117") == hostOf("http://jackitt:9117") {
		t.Fatal("a non-ASCII host matched the saved ASCII host")
	}
	if hostOf("HTTP://Jackett:9117/x") != hostOf("http://jackett:9117") {
		t.Fatal("plain addresses changed")
	}
}

func TestMoveAddressNonASCIIHost(t *testing.T) {
	if _, err := moveAddress("http://sonİrr:8989"); err == nil || !strings.Contains(err.Error(), "xn--") {
		t.Fatalf("got %v", err)
	}
	if a, err := moveAddress("http://Sonarr:8989/"); err != nil || a != "http://sonarr:8989" {
		t.Fatal(a, err)
	}
}
