package sources

import (
	"errors"
	"net"
	"net/url"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
)

// ExplainVia is Explain for one Source: when it searches through Prowlarr or
// Jackett and that app does not answer, it names that app and what to do.
func ExplainVia(sourceURL string, err error, dial doctor.Dial) string {
	return explainWith(sourceURL, err, CauseAt(err, sourceURL, dial), dial)
}

// explainWith is ExplainVia with the cause already worked out.
func explainWith(sourceURL string, err error, c doctor.Cause, dial doctor.Dial) string {
	text := Explain(err)
	if text == metadataLine {
		return text
	}
	if line := doctor.Line(c); line != "" {
		text = line
	}
	if se := (*Error)(nil); errors.As(err, &se) && se.mainApp != "" {
		return mainAddressWords[se.mainApp]
	}
	if c == doctor.WrongApp {
		if app := mainAddressOf(sourceURL); app != "" {
			return mainAddressWords[app]
		}
		if isWebsiteAddress(sourceURL) {
			return websiteWords
		}
	}
	// A bare website has nothing at the feed path HolyArrs adds (/api).
	if c == doctor.NotFound && isWebsiteAddress(sourceURL) && bareAddress(sourceURL) {
		return websiteWords
	}
	switch {
	case c == doctor.Refused, c == doctor.Timeout, c == doctor.DNS:
	case c == doctor.Unknown && strings.HasPrefix(text, "HolyArrs could not reach the Source"):
	default:
		return text
	}
	via := bridgeOf(sourceURL)
	if via == "" {
		if line := doctor.NameLine(c, sourceURL, dial); line != "" {
			return line
		}
		return text
	}
	return via + " isn't answering. Sources brought in from " + via + " search through it, so keep " + via + " running, or change the address."
}

// mainAddressWords say what to do when a Source address is Prowlarr's or Jackett's main page.
var mainAddressWords = map[string]string{
	"Prowlarr": "That is Prowlarr's main address, not one site's feed. Connect Prowlarr under Prowlarr or Jackett on this page to bring in all its sites, or paste one site's Torznab feed address from Prowlarr.",
	"Jackett":  "That is Jackett's main address, not one site's feed. Connect Jackett under Prowlarr or Jackett on this page to bring in all its sites, or paste one site's Torznab feed address from Jackett.",
}

// websiteWords say what to do when a Source address is a website's front page.
const websiteWords = "That address is a website's own page, not a feed, so HolyArrs cannot read it. A site like 1337x has no Torznab feed of its own: add it in Prowlarr or Jackett, then connect that app here or paste the site's Torznab feed address from it."

// isWebsiteAddress says whether a Source address is a public website's page
// (a dotted name on the usual web port, with no feed path), which is never a
// Torznab or Newznab feed: the site's own address or one of its pages.
func isWebsiteAddress(sourceURL string) bool {
	u, err := url.Parse(strings.TrimSpace(sourceURL))
	if err != nil || u.Hostname() == "" || u.Port() != "" || prowlarrSitePath.MatchString(strings.TrimSuffix(u.Path, "/")) || strings.Contains(u.Path, "/api/v2.0/indexers/") {
		return false
	}
	for _, part := range strings.Split(strings.ToLower(u.Path), "/") {
		if part == "api" || strings.HasPrefix(part, "rss") || strings.HasSuffix(part, ".xml") || strings.HasSuffix(part, ".rss") {
			return false
		}
	}
	return net.ParseIP(u.Hostname()) == nil && strings.Contains(u.Hostname(), ".")
}

// bareAddress says whether an address names only a host, with no path.
func bareAddress(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && strings.Trim(u.Path, "/") == ""
}

// mainAddressOf names Prowlarr or Jackett when a Source address is that app's
// own main page (no site path) on its usual port; such a page is not a feed.
func mainAddressOf(sourceURL string) string {
	u, err := url.Parse(strings.TrimSpace(sourceURL))
	if err != nil || u.Host == "" {
		return ""
	}
	if p := strings.Trim(u.Path, "/"); p != "" && p != "api" {
		return ""
	}
	switch u.Port() {
	case findPorts[BridgeKindProwlarr]:
		return "Prowlarr"
	case findPorts[BridgeKindJackett]:
		return "Jackett"
	}
	return ""
}

// bridgeOf names the app a Source's address goes through ("" for a site of its own).
func bridgeOf(sourceURL string) string {
	u, err := url.Parse(sourceURL)
	if err != nil {
		return ""
	}
	p := strings.TrimSuffix(u.Path, "/")
	switch {
	case strings.Contains(p, "/api/v2.0/indexers/"):
		return "Jackett"
	case prowlarrSitePath.MatchString(strings.TrimSuffix(p, "/api")):
		return "Prowlarr"
	}
	return ""
}
