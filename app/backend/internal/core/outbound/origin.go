package outbound

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// Origin is a link's scheme://host[:port] for telling whether two links reach
// the same server, or "" when it cannot be read. Only A-Z are lower-cased:
// the HTTP client sends a non-ASCII name to its punycode form, so a full
// Unicode lower-case (İ to i) would match a name it never dials.
func Origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return LowerASCII(u.Scheme + "://" + u.Host)
}

// SameOriginRedirect is a CheckRedirect for calls that carry a secret in a
// header of their own: Go copies such a header to wherever a redirect leads.
// It follows one only to the first call's scheme, host and port; any other is
// left alone, so the caller sees the 3xx answer.
func SameOriginRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if len(via) > 0 && Origin(req.URL.String()) != Origin(via[0].URL.String()) {
		return http.ErrUseLastResponse
	}
	return nil
}

// LowerASCII lower-cases A-Z and leaves every other byte as it is.
func LowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// ASCIIHost says a host is plain ASCII, the only kind an address here may
// carry.
func ASCIIHost(host string) bool {
	for i := 0; i < len(host); i++ {
		if host[i] >= 0x80 {
			return false
		}
	}
	return true
}

// HostErr is nil for a plain ASCII host, else base with a note to give the
// name in its xn-- form.
func HostErr(host string, base error) error {
	if ASCIIHost(host) {
		return nil
	}
	return fmt.Errorf("%w (the server name has letters outside a-z: give its xn-- form)", base)
}
