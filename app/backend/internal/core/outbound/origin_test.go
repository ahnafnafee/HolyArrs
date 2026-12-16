package outbound

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestOriginASCIIOnly(t *testing.T) {
	if Origin("HTTP://QBit:8080/x") != "http://qbit:8080" {
		t.Fatal(Origin("HTTP://QBit:8080/x"))
	}
	// İ folds to i under a Unicode lower-case, but the client dials xn--qbit-swc.
	if Origin("http://qbİt:8080") == Origin("http://qbit:8080") {
		t.Fatal("a non-ASCII host matched an ASCII one")
	}
	if Origin("http://Kodi") == Origin("http://kodi") {
		t.Fatal("Kelvin sign matched k")
	}
	if !ASCIIHost("qbit:8080") || ASCIIHost("qbİt:8080") {
		t.Fatal("ASCIIHost")
	}
}

func TestHostErr(t *testing.T) {
	base := errors.New("bad address")
	if HostErr("qbit:8080", base) != nil {
		t.Fatal("plain host refused")
	}
	err := HostErr("qbİt:8080", base)
	if !errors.Is(err, base) || !strings.Contains(err.Error(), "xn--") {
		t.Fatalf("got %v", err)
	}
}

func TestSameOriginRedirect(t *testing.T) {
	req := func(u string) *http.Request {
		r, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := []*http.Request{req("https://plex.tv/api")}
	for to, follow := range map[string]bool{
		"https://plex.tv/other":                true,
		"https://PLEX.TV/other":                true,
		"http://plex.tv/api":                   false,
		"https://clients.plex.tv/api":          false,
		"https://plex.tv.evil.example/api":     false,
		"https://plex.tv@evil.example/api":     false,
		"https://plex.tv:8443/api":             false,
		"https://evil.example/https://plex.tv": false,
	} {
		err := SameOriginRedirect(req(to), first)
		if follow && err != nil || !follow && !errors.Is(err, http.ErrUseLastResponse) {
			t.Errorf("%s: follow %v, got %v", to, follow, err)
		}
	}
	// Judged against the first call, not the last hop, and never endless.
	if err := SameOriginRedirect(req("https://b.example/"), []*http.Request{first[0], req("https://b.example/")}); !errors.Is(err, http.ErrUseLastResponse) {
		t.Errorf("second hop: %v", err)
	}
	loop := make([]*http.Request, 10)
	for i := range loop {
		loop[i] = first[0]
	}
	if err := SameOriginRedirect(first[0], loop); err == nil || errors.Is(err, http.ErrUseLastResponse) {
		t.Errorf("loop: %v", err)
	}
}
