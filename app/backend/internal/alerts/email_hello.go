package alerts

import (
	"strings"

	"golang.org/x/net/idna"
)

// helloName is what HolyArrs calls itself to the mail server (EHLO): the From
// address's domain. Go's own default is "localhost", which some relays
// (Google's among them) drop.
func helloName(from string) string {
	domain := from[strings.LastIndex(from, "@")+1:]
	if strings.HasPrefix(domain, "[") {
		return domain // an address literal, sent as it is
	}
	// EHLO takes plain ASCII, so an accented domain goes as punycode.
	if ascii, err := idna.Lookup.ToASCII(domain); err == nil && ascii != "" {
		return ascii
	}
	return "localhost"
}
