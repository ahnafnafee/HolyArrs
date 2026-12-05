package accounts

import "testing"

// The kept sign-in key matches only the server the HTTP client would dial:
// a name with a non-ASCII letter is not folded onto a plain ASCII name.
func TestKeyOriginKeepsNonASCIIHostApart(t *testing.T) {
	if a, b := keyOrigin("http://jellyfİn:8096"), keyOrigin("http://jellyfin:8096"); a == b {
		t.Fatalf("keyOrigin folded %q onto %q", a, b)
	}
	if a, b := keyOrigin(" HTTP://Jellyfin:8096/web "), keyOrigin("http://jellyfin:8096"); a != b {
		t.Fatalf("keyOrigin(%q) != %q", a, b)
	}
}
